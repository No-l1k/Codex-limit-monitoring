package main

import (
	"bufio"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"io/fs"
	"monitor/wire"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Cursor struct {
	Offset                           int64
	Skip, Gap, Checked               bool
	Session, Account, Model, Project string
	Total                            wire.Tokens
}
type State struct {
	wire.Enrollment
	Server, Tag, Issue string
	Start, SkipUntil   int64
	Paused             bool
	DisableUpdates     bool
	PendingGap         bool
	Files              map[string]*Cursor
	Queue              []wire.Event
	Repairs            []wire.Repair
	checking           []*Cursor
	// Only valid while reading logs. Never serialize the currently signed-in account.
	active       string
	verifiedFrom int64
}

func tag(key, value string) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(value))
	return hex.EncodeToString(h.Sum(nil))
}

type limitWindow struct {
	Used    *float64 `json:"used_percent"`
	Minutes int      `json:"window_minutes"`
	Reset   int64    `json:"resets_at"`
}

func proPlan(plan string) bool { return plan == "pro" || plan == "prolite" }

type payload struct {
	Type, ID, Cwd, Model, Originator string
	Source                           json.RawMessage
	Account                          string `json:"creator_account_id"`
	Fork                             string `json:"forked_from_id"`
	Info                             *struct {
		Last  *wire.Tokens `json:"last_token_usage"`
		Total *wire.Tokens `json:"total_token_usage"`
	}
	Rate *struct {
		Plan      string       `json:"plan_type"`
		Limit     string       `json:"limit_id"`
		Primary   *limitWindow `json:"primary"`
		Secondary *limitWindow `json:"secondary"`
	} `json:"rate_limits"`
}

func project(s string) string {
	p := filepath.Base(strings.ReplaceAll(s, "\\", "/"))
	if p == "." || p == "/" || p == "\\" || len(p) > 240 || strings.ContainsAny(p, ":/\\") {
		return "Без проекта"
	}
	return p
}
func (s *State) consume(c *Cursor, line []byte) {
	var rec struct {
		Timestamp time.Time
		Type      string
		Payload   payload
	}
	if json.Unmarshal(line, &rec) != nil {
		c.Gap = true
		return
	}
	at := rec.Timestamp.UnixMilli()
	p := rec.Payload
	switch rec.Type {
	case "session_meta":
		if c.Session != "" {
			c.Gap = true
			return
		}
		if at < s.Start || bytes.Contains(p.Source, []byte("subagent")) || p.Originator != "" && p.Originator != "Codex Desktop" {
			c.Skip = true
			return
		}
		if p.Account == "" || p.ID == "" {
			s.Issue = "Нет привязки аккаунта в журнале"
			c.Skip = true
			return
		}
		c.Account = tag(s.Salt, p.Account)
		c.Session = tag(s.Salt, p.ID)
		c.Project = project(p.Cwd)
		c.Gap = p.Fork != ""
	case "turn_context":
		c.Model = p.Model
		if p.Cwd != "" {
			c.Project = project(p.Cwd)
		}
	case "event_msg":
		if p.Type != "token_count" || c.Session == "" {
			return
		}
		var delta wire.Tokens
		gap := c.Gap
		if p.Info != nil && p.Info.Total != nil {
			t := *p.Info.Total
			delta = t.Minus(c.Total)
			// A continuation may inherit millions of tokens from its parent.
			// Keep the full counter for the next delta and for stable event IDs.
			if last := p.Info.Last; c.Total == (wire.Tokens{}) && last != nil && last.Valid() && last.Volume() > 0 && t.Valid() && t.Minus(*last).Valid() {
				delta = *last
			}
			c.Total = t
			c.Gap = false
			if !delta.Valid() || gap {
				gap = true
				delta = wire.Tokens{}
			}
		}
		// Always advance cumulative totals, even on a different account. Otherwise
		// its usage would be billed to the first response after switching back.
		if at < s.SkipUntil || at < s.Start || s.Paused {
			return
		}
		if s.active == "" || at < s.verifiedFrom {
			if delta.Volume() > 0 && (s.Tag == "" || c.Account == s.Tag) && (s.active == "" || c.Account == s.active) {
				s.PendingGap = true
			}
			return
		}
		if c.Account != s.active || (s.Tag != "" && s.Tag != s.active) {
			return
		}
		if p.Rate == nil || !proPlan(p.Rate.Plan) || p.Rate.Limit != "codex" {
			if delta.Volume() == 0 {
				return
			}
			s.Issue = "Ожидается подтверждение тарифа Pro"
			c.Gap = p.Rate != nil && p.Rate.Plan != "" && !proPlan(p.Rate.Plan)
			return
		}
		if s.Tag == "" {
			s.Tag = c.Account
		}
		if (c.Model == "" || len(c.Model) > 120) && delta.Volume() > 0 {
			c.Model = "Неизвестная модель"
			gap = true
		}
		ev := wire.Event{At: at, Session: c.Session, Model: c.Model, Project: c.Project, Tokens: delta, Gap: gap}
		for _, w := range []*limitWindow{p.Rate.Primary, p.Rate.Secondary} {
			if w != nil && w.Minutes == 10080 && w.Used != nil && *w.Used >= 0 && *w.Used <= 100 && w.Reset*1000 > at && w.Reset*1000 <= at+8*86400000 {
				ev.Reading = &wire.Reading{Used: *w.Used, End: w.Reset * 1000}
				break
			}
		}
		if ev.Reading == nil && delta.Volume() == 0 && !gap {
			return
		}
		ev.Gap = ev.Gap || s.PendingGap
		s.PendingGap = false
		if s.Issue == "Ожидается подтверждение тарифа Pro" {
			s.Issue = ""
		}
		// Use only identifier, timestamp and cumulative totals for deduplication.
		b, _ := json.Marshal([]any{c.Session, at, c.Total, ev.Reading})
		ev.ID = tag(s.Salt, string(b))
		s.Queue = append(s.Queue, ev)
	}
}
func (s *State) readLogs(root string, initial bool) error {
	if s.Files == nil {
		s.Files = map[string]*Cursor{}
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		k := tag(s.Salt, path)
		c := s.Files[k]
		if initial {
			s.Files[k] = &Cursor{Skip: true}
			return nil
		}
		if c == nil {
			c = &Cursor{Checked: true}
			s.Files[k] = c
		}
		if c.Skip {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		audit := !c.Checked && c.Offset > 0 && c.Session != "" && s.active != "" && c.Account == s.active && s.Tag == s.active
		if info.Size() == c.Offset && !audit {
			return nil
		}
		if info.Size() < c.Offset {
			c.Skip = true
			s.Issue = "Файл журнала был усечён"
			return nil
		}
		f, e := os.Open(path)
		if e != nil {
			return e
		}
		defer f.Close()
		if audit {
			if e = s.auditFirst(io.LimitReader(f, c.Offset), c); e != nil {
				return e
			}
			s.checking = append(s.checking, c)
		}
		if _, e = f.Seek(c.Offset, io.SeekStart); e != nil {
			return e
		}
		r := bufio.NewReader(f)
		for !c.Skip {
			line, e := r.ReadBytes('\n')
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			if bytes.Contains(line, []byte("token_count")) || bytes.Contains(line, []byte("session_meta")) || bytes.Contains(line, []byte("turn_context")) {
				s.consume(c, line)
			}
			c.Offset += int64(len(line))
		}
		return nil
	})
}

// Reconstruct only the first nonzero snapshot inside the saved cursor.
// The scratch queue never enters normal ingestion, even for skipped history.
func (s *State) auditFirst(src io.Reader, c *Cursor) error {
	probe := State{Enrollment: s.Enrollment, Tag: s.Tag, Start: s.Start, active: s.active}
	var cur Cursor
	r := bufio.NewReader(src)
	for {
		line, err := r.ReadBytes('\n')
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if !bytes.Contains(line, []byte("token_count")) && !bytes.Contains(line, []byte("session_meta")) && !bytes.Contains(line, []byte("turn_context")) {
			continue
		}
		probe.Queue = nil
		probe.consume(&cur, line)
		if cur.Skip {
			return nil
		}
		if cur.Total.Volume() == 0 {
			continue
		}
		if cur.Session == c.Session && cur.Account == c.Account && len(probe.Queue) == 1 {
			ev := probe.Queue[0]
			if ev.Volume() > 0 && cur.Total.Volume() > ev.Volume() {
				s.Repairs = append(s.Repairs, wire.Repair{ID: ev.ID, At: ev.At, Before: cur.Total, After: ev.Tokens})
			}
		}
		return nil
	}
}

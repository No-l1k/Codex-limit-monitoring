package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"monitor/wire"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Never rewind live cursors or upload messages. Only revisit files already
// tracked for this account, up to their last committed complete line.
func (s *State) historical(root string, r wire.Recovery) ([]wire.Event, error) {
	if s.Paused || s.Tag == "" || r.From >= r.Until || r.Until-r.From > 14*86400000 {
		return nil, errors.New("Проверьте период, подключение и паузу")
	}
	probe := State{Enrollment: s.Enrollment, Tag: s.Tag, active: s.Tag, Start: s.Start, SkipUntil: max(s.SkipUntil, r.From)}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		old := s.Files[tag(s.Salt, path)]
		if old == nil || old.Skip || old.Account != s.Tag || old.Offset <= 0 {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		br := bufio.NewReader(io.LimitReader(f, old.Offset))
		var cur Cursor
		for !cur.Skip {
			line, err := br.ReadBytes('\n')
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if !bytes.Contains(line, []byte("token_count")) && !bytes.Contains(line, []byte("session_meta")) && !bytes.Contains(line, []byte("turn_context")) {
				continue
			}
			n := len(probe.Queue)
			probe.consume(&cur, line)
			if cur.Session != "" && cur.Session != old.Session {
				return errors.New("Журнал был заменён")
			}
			if len(probe.Queue) > n && probe.Queue[n].At >= r.Until {
				probe.Queue = probe.Queue[:n]
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(probe.Queue, func(i, j int) bool { return probe.Queue[i].At < probe.Queue[j].At })
	return probe.Queue, nil
}

// A request only prepares an owner preview. It cannot change the active period.
func (s *State) prepareHistory(root string, r wire.Recovery) error {
	if r.Request == "" || s.Paused || s.Tag == "" {
		return nil
	}
	before := activeIdentity(root, s.Salt)
	if before.hash != s.Tag {
		return nil
	}
	packet := wire.Packet{Tag: s.Tag, RecoveryID: r.Request}
	verified := before.modified/int64(time.Millisecond) + 1
	floor := max(s.SkipUntil, s.Start)
	if !r.ReviewHistory {
		floor = max(floor, verified)
	}
	switch {
	case r.From < time.Now().Add(-15*24*time.Hour).UnixMilli() || r.Until > time.Now().UnixMilli() || r.Until <= r.From:
		return errors.New("Недопустимый интервал")
	case r.Until <= floor:
		packet.Issue = "boundary"
		packet.AvailableFrom = floor
	default:
		if r.From < floor {
			r.From = floor
			packet.AvailableFrom = r.From
		}
		events, err := s.historical(root, r)
		switch {
		case err != nil:
			packet.Issue = "logs"
		case len(events) == 0:
			packet.Issue = "empty"
		default:
			packet.Events = events
			for _, ev := range events {
				if ev.At < verified {
					packet.Unverified++
				}
			}
			if b, _ := json.Marshal(packet); len(b) > (2<<20)-1024 {
				packet.Events = nil
				packet.Unverified = 0
				packet.Issue = "large"
			}
		}
	}
	if before != activeIdentity(root, s.Salt) {
		return nil
	}
	return post(s.Server, "recover", s.Key, packet, nil)
}

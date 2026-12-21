package main

import (
	"database/sql"
	"encoding/json"
	"monitor/wire"
	"sort"
)

// A single transaction applies the requested prefix or leaves the live period intact.
func (c *Config) restore(tx *sql.Tx, id int, since int64, p wire.Packet) error {
	r := c.Recovery
	if r == nil || r.Device != id || r.Request != p.RecoveryID || r.Expires <= now() || c.Pending != nil || r.Until != c.Start || r.From >= r.Until || len(p.Events) == 0 || p.Tag != c.Tag || len(p.Repairs) > 0 {
		return invalid
	}
	for _, e := range p.Events {
		if e.At < r.From || e.At < since || e.At >= r.Until {
			return invalid
		}
	}
	for _, e := range p.Events {
		if err := c.insertEvent(tx, id, e, false); err != nil {
			return err
		}
	}
	return c.extendPeriod(tx, r)
}

func (c *Config) extendPeriod(tx *sql.Tx, r *wire.Recovery) error {
	c.clearRecovery()
	c.Start = r.From
	c.ID++
	rows, err := list(tx, c)
	if err != nil {
		return err
	}
	if len(rows) == 0 || rows[0].At >= r.Until {
		return invalid
	}

	if c.BaseAt == r.Until {
		c.BaseAt = c.Start
		c.First = nil
	}
	for _, row := range rows {
		if row.Reading == nil {
			continue
		}
		sample := Sample{*row.Reading, row.At}
		if c.First == nil && row.At >= c.BaseAt {
			c.First = &sample
		}
		if c.Last == nil || row.At > c.Last.At {
			c.Last = &sample
		}
	}
	if c.Last != nil && c.Last.End <= now() {
		return invalid
	}
	return nil
}

func (c *Config) clearRecovery() {
	c.Recovery = nil
	c.Stage = nil
	c.Archive = nil
}

type preview struct {
	wire.Recovery
	Unverified    int
	Ready         bool
	Issue         string
	AvailableFrom int64
	Count         int
	Tokens        int64
	Cost          float64
	First, Last   *Sample
	Uncertain     bool
}

func (c *Config) stageHistory(since int64, p wire.Packet) error {
	r := c.Recovery
	if r == nil || c.Stage != nil || p.RecoveryID != r.Request || p.Tag != c.Tag || len(p.Repairs) > 0 {
		return invalid
	}
	if p.Unverified < 0 || p.Unverified > len(p.Events) {
		return invalid
	}
	switch p.Issue {
	case "boundary", "empty", "large", "logs":
		if len(p.Events) > 0 {
			return invalid
		}
	case "":
		if len(p.Events) == 0 {
			return invalid
		}
		seen := map[string]bool{}
		for _, e := range p.Events {
			if e.At < since || e.At < r.From || e.At >= r.Until || !validEvent(e) {
				return invalid
			}
		}
		events := p.Events[:0]
		for _, e := range p.Events {
			if !seen[e.ID] {
				seen[e.ID] = true
				events = append(events, e)
			}
		}
		p.Events = events
		sort.SliceStable(p.Events, func(i, j int) bool { return p.Events[i].At < p.Events[j].At })
	default:
		return invalid
	}
	c.Stage = &p
	return nil
}

func (c *Config) previewHistory() *preview {
	if c.Recovery == nil {
		return nil
	}
	if c.Archive != nil {
		return c.Archive
	}
	v := &preview{Recovery: *c.Recovery}
	if c.Stage == nil {
		return v
	}
	v.Unverified = c.Stage.Unverified
	v.Issue = c.Stage.Issue
	v.AvailableFrom = c.Stage.AvailableFrom
	for _, e := range c.Stage.Events {
		v.add(c, e)
	}
	v.check(c)
	return v
}
func (v *preview) add(c *Config, e wire.Event) {
	v.Count++
	v.Ready = true
	v.Tokens += e.Volume()
	m := c.Models[e.Model]
	v.Cost += m.cost(e.Tokens)
	if e.Gap || e.Volume() > 0 && m.Volume() == 0 {
		v.Uncertain = true
	}
	if e.Reading == nil {
		return
	}
	if c.Last != nil && e.Reading.End != c.Last.End || v.Last != nil && v.Last.Used > e.Reading.Used {
		v.Uncertain = true
	}
	v.Last = &Sample{*e.Reading, e.At}
	if v.First == nil {
		v.First = v.Last
	}
}
func (v *preview) check(c *Config) {
	if v.Last == nil || c.First != nil && v.Last.Used > c.First.Used {
		v.Uncertain = true
	}

}

const retention = 14 * day

// Archive previews are tied to the current period and expire before the
// oldest selected event ages out. No second copy of the events in settings.
func (c *Config) previewArchive(tx *sql.Tx) error {
	r := c.Recovery
	rows, err := tx.Query("SELECT at,body FROM archive WHERE at>=? AND at<? ORDER BY at,id,device", r.From, r.Until)
	if err != nil {
		return err
	}
	defer rows.Close()
	v := &preview{Recovery: *r}
	for rows.Next() {
		var at int64
		var body []byte
		if err = rows.Scan(&at, &body); err != nil {
			return err
		}
		var e wire.Event
		if err = json.Unmarshal(body, &e); err != nil {
			return err
		}
		r.Expires = min(r.Expires, at+retention)
		v.add(c, e)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	v.Expires = r.Expires
	v.check(c)
	if !v.Ready {
		v.Issue = "noArchive"
	}
	c.Archive = v
	return nil
}

func (c *Config) restoreArchive(tx *sql.Tx) error {
	r := c.Recovery
	if r == nil || r.Device != 0 || c.Archive == nil || !c.Archive.Ready || r.Until != c.Start || r.Expires <= now() || c.Pending != nil {
		return invalid
	}
	res, err := tx.Exec("INSERT INTO events SELECT device,id,at,body FROM archive WHERE at>=? AND at<?", r.From, r.Until)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n != int64(c.Archive.Count) {
		return invalid
	}
	if _, err = tx.Exec("DELETE FROM archive WHERE at>=? AND at<?", r.From, r.Until); err != nil {
		return err
	}
	return c.extendPeriod(tx, r)
}

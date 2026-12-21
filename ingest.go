package main

import (
	"database/sql"
	"encoding/json"
	"monitor/wire"
	"sort"
)

func (c *Config) ingest(tx *sql.Tx, id int, since int64, p wire.Packet) error {
	if len(p.Repairs) > 300 || len(p.Events) > 500 || len(p.Issue) > 240 {
		return invalid
	}
	if len(p.Repairs) > 0 && (c.Tag != "" && c.Tag != p.Tag || p.CounterVersion != 2) {
		return invalid
	}
	if p.Tag != "" || len(p.Repairs) > 0 || len(p.Events) > 0 {
		if len(p.Tag) != 64 {
			return invalid
		}
		if c.Tag == "" && len(p.Events) > 0 {
			c.Tag = p.Tag
		}
		if c.Tag != "" && p.Tag != c.Tag {
			_, e := tx.Exec("UPDATE devices SET issue=? WHERE id=?", "Другой аккаунт Pro", id)
			return e
		}
	}
	sort.SliceStable(p.Events, func(i, j int) bool { return p.Events[i].At < p.Events[j].At })
	for _, r := range p.Events {
		// A single offline batch can span the scheduled reset.
		if c.Last != nil && r.At >= c.Last.End && c.Last.End <= now() && c.Pending == nil {
			if e := c.reset(tx, c.Last.End); e != nil {
				return e
			}
		}
		if r.At < c.Start || r.At < since {
			continue
		}
		if err := c.insertEvent(tx, id, r, true); err != nil {
			return err
		}
	}
	if len(p.Repairs) > 0 {
		if c.Tag == "" {
			return invalid
		}
		if err := c.repair(tx, id, since, p.Repairs); err != nil {
			return err
		}
	}
	if c.Counters == nil {
		c.Counters = map[int]int{}
	}
	c.Counters[id] = p.CounterVersion
	if e := c.roll(tx); e != nil {
		return e
	}
	_, e := tx.Exec("UPDATE devices SET issue=? WHERE id=?", p.Issue, id)
	return e
}

func (c *Config) insertEvent(tx *sql.Tx, id int, r wire.Event, live bool) error {
	if !validEvent(r) {
		return invalid
	}
	b, e := json.Marshal(r)
	if e != nil {
		return e
	}
	res, e := tx.Exec("INSERT OR IGNORE INTO events VALUES(?,?,?,?)", id, r.ID, r.At, string(b))
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	if live && r.Reading != nil {
		c.observe(Sample{*r.Reading, r.At}, true)
	}
	if r.Volume() > 0 {
		if _, ok := c.Models[r.Model]; !ok {
			c.Models[r.Model] = Model{}
		}
	}
	return nil
}

func validEvent(r wire.Event) bool {
	if r.At > now() || !r.Valid() || len(r.ID) == 0 || len(r.ID) > 100 || len(r.Model) > 120 || len(r.Session) > 100 || len(r.Project) > 256 {
		return false
	}
	if s := r.Reading; s != nil && (s.End <= r.At || s.End > r.At+8*day || s.Used < 0 || s.Used > 100) {
		return false
	}
	return true
}

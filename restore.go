package main

import (
	"database/sql"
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
}

type preview struct {
	wire.Recovery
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
	v := &preview{Recovery: *c.Recovery}
	if c.Stage == nil {
		return v
	}
	v.Issue = c.Stage.Issue
	v.AvailableFrom = c.Stage.AvailableFrom
	v.Count = len(c.Stage.Events)
	v.Ready = v.Count > 0
	for _, e := range c.Stage.Events {
		v.Tokens += e.Volume()
		m := c.Models[e.Model]
		v.Cost += m.cost(e.Tokens)
		if e.Gap || e.Volume() > 0 && m.Volume() == 0 {
			v.Uncertain = true
		}
		if e.Reading == nil {
			continue
		}
		if c.Last != nil && e.Reading.End != c.Last.End || v.Last != nil && v.Last.Used > e.Reading.Used {
			v.Uncertain = true
		}
		v.Last = &Sample{*e.Reading, e.At}
		if v.First == nil {
			v.First = v.Last
		}
	}
	if v.Last == nil || c.First != nil && v.Last.Used > c.First.Used {
		v.Uncertain = true
	}
	return v
}

package main

import (
	"database/sql"
	"encoding/json"
	"monitor/wire"
)

const astra = "gpt-6.3-astra"
const sol = "gpt-6.2-sol"
const linkedSource = "Astra × 0,5 · оценка"

type storedEvent struct {
	wire.Event
	Removed int64 `json:",omitempty"`
}

func (c *Config) setModel(name string, m Model) {
	old := c.Models[astra]
	other := c.Models[sol]
	c.Models[name] = m
	if name == astra && (other.Volume() == 0 || (other.Source == linkedSource && other.Tokens == old.Tokens && other.Percent == old.Percent/2)) {
		c.Models[sol] = Model{m.Tokens, m.Percent / 2, linkedSource}
	}
}

// Only adjust a full-period calibration if the exact three counters form a
// chronological prefix of that model before this batch. Never guess a cutoff.
func (c *Config) repair(tx *sql.Tx, id int, since int64, changes []wire.Repair) error {
	rows, err := list(tx, c)
	if err != nil {
		return err
	}
	m := c.Models[astra]
	remaining := m.Tokens
	prefix := map[string]bool{}
	for _, r := range rows {
		if r.Model != astra || r.Volume() == 0 {
			continue
		}
		remaining = remaining.Minus(r.Tokens)
		if r.Device == id {
			prefix[r.ID] = true
		}
		if !remaining.Valid() || remaining.Volume() == 0 {
			break
		}
	}
	matched := remaining == (wire.Tokens{}) && m.Source == "Pro · весь период"
	original := m
	for _, fix := range changes {
		if fix.At < c.Start || fix.At < since {
			continue
		}
		diff := fix.Before.Minus(fix.After)
		if len(fix.ID) != 64 || !fix.Before.Valid() || !fix.After.Valid() || fix.After.Volume() == 0 || !diff.Valid() || diff.Volume() == 0 {
			return invalid
		}
		var body []byte
		err = tx.QueryRow("SELECT body FROM events WHERE device=? AND id=? AND at=?", id, fix.ID, fix.At).Scan(&body)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return err
		}
		var r storedEvent
		if err = json.Unmarshal(body, &r); err != nil {
			return err
		}
		if r.Removed != 0 || r.Tokens != fix.Before {
			continue
		}
		r.Tokens = fix.After
		r.Removed = diff.Volume()
		body, err = json.Marshal(r)
		if err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE events SET body=? WHERE device=? AND id=?", string(body), id, fix.ID); err != nil {
			return err
		}
		if matched && prefix[fix.ID] {
			m.Tokens = m.Tokens.Minus(diff)
		}
	}
	if original != m {
		c.setModel(astra, m)
	}
	return nil
}

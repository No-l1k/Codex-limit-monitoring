package main

import (
	"database/sql"
	"monitor/wire"
	"strings"
	"testing"
)

func database(t *testing.T) *App {
	t.Helper()
	a, e := open(":memory:", "http://127.0.0.1:8080")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.db.Close() })
	if e = a.transaction(func(tx *sql.Tx, c *Config) error { c.Start = now() - day; return nil }); e != nil {
		t.Fatal(e)
	}
	return a
}
func sample(at int64, id string, p float64) wire.Event {
	return wire.Event{ID: id, At: at, Reading: &wire.Reading{Used: p, End: at + day}, Tokens: wire.Tokens{Input: 13352887, Cached: 12990332, Output: 43310}, Model: "gpt-6.3-astra"}
}
func send(t *testing.T, a *App, events ...wire.Event) {
	t.Helper()
	e := a.transaction(func(tx *sql.Tx, c *Config) error {
		return c.ingest(tx, 1, 0, wire.Packet{Tag: strings.Repeat("a", 64), Events: events})
	})
	if e != nil {
		t.Fatal(e)
	}
}
func check(t *testing.T, a *App, f func(*Config, []Row)) {
	t.Helper()
	e := a.transaction(func(tx *sql.Tx, c *Config) error {
		r, e := list(tx, c)
		if e == nil {
			f(c, r)
		}
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
}
func TestResetAndReplay(t *testing.T) {
	a := database(t)
	ts := now() - 5000
	first := sample(ts, "a", 76)
	low := sample(ts+1000, "b", 2)
	low.Reading.End = first.Reading.End
	last := sample(ts+2000, "c", 3)
	late := sample(ts-10, "d", 30)
	send(t, a, first, first)
	send(t, a, late)
	check(t, a, func(c *Config, r []Row) {
		if c.Pending != nil || len(r) != 2 || r[0].Cost != 0.95 || c.Last.Used != 76 {
			t.Fatal(c, r)
		}
	})
	send(t, a, last, low)
	if e := a.transaction(func(tx *sql.Tx, c *Config) error {
		if c.Pending == nil || c.Pending.After.At != low.At {
			t.Fatal(c)
		}
		return c.reset(tx, low.At)
	}); e != nil {
		t.Fatal(e)
	}
	send(t, a, first, low, late, last)
	check(t, a, func(c *Config, r []Row) {
		if c.ID != 2 || c.Pending != nil || len(r) != 2 || c.First.Used != 2 || c.Last.Used != 3 {
			t.Fatal(c, r)
		}
	})
}
func TestScheduledAndCalibration(t *testing.T) {
	a := database(t)
	ts := now() - 8000
	before := sample(ts, "a", 99)
	before.Reading.End = ts + 1
	after := sample(ts+1000, "b", 1)
	after.Model = "gpt-6.2-sol"
	send(t, a, before, after)
	check(t, a, func(c *Config, r []Row) {
		if c.ID != 2 || c.Pending != nil || len(r) != 1 || !r[0].Unknown {
			t.Fatal(c, r)
		}
		c.Models[after.Model] = Model{after.Tokens, 2, "test"}
	})
	check(t, a, func(c *Config, r []Row) {
		if r[0].Cost != 2 || r[0].Unknown {
			t.Fatal(r)
		}
	})
}
func TestWrongAccount(t *testing.T) {
	a := database(t)
	send(t, a, sample(now()-100, "e", 10))
	if e := a.transaction(func(tx *sql.Tx, c *Config) error {
		return c.ingest(tx, 2, 0, wire.Packet{Tag: strings.Repeat("b", 64), Events: []wire.Event{sample(now(), "f", 20)}})
	}); e != nil {
		t.Fatal(e)
	}
	check(t, a, func(c *Config, r []Row) {
		if len(r) != 1 || c.Last.Used != 10 {
			t.Fatal(r)
		}
	})
}

package main

import (
	"bytes"
	"database/sql"
	"monitor/wire"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRepairPeriod(t *testing.T) {
	a := database(t)
	x := sample(now()-5000, strings.Repeat("x", 64), 10)
	y := sample(x.At+1, strings.Repeat("y", 64), 11)
	send(t, a, x, y)
	m := Model{x.Tokens, 10, "Pro · весь период"}
	if err := a.transaction(func(tx *sql.Tx, c *Config) error { c.setModel(astra, m); return nil }); err != nil {
		t.Fatal(err)
	}
	small := wire.Tokens{Input: 100, Cached: 80, Output: 4}
	packet := wire.Packet{CounterVersion: 2, Tag: strings.Repeat("a", 64), Repairs: []wire.Repair{{ID: x.ID, At: x.At, Before: x.Tokens, After: small}, {ID: y.ID, At: y.At, Before: y.Tokens, After: small}}}
	deliver := func(id int, since int64) error {
		return a.transaction(func(tx *sql.Tx, c *Config) error { return c.ingest(tx, id, since, packet) })
	}
	for _, i := range []int{2, 1} {
		if e := deliver(i, y.At); e != nil {
			t.Fatal(e)
		}
	}
	check(t, a, func(c *Config, r []Row) {
		if r[0].Removed != 0 || r[1].Tokens != small || c.Models[astra] != m {
			t.Fatal(r)
		}
	})
	for range 2 {
		if e := deliver(1, 0); e != nil {
			t.Fatal(e)
		}
	}
	check(t, a, func(c *Config, r []Row) {
		if len(r) != 2 || r[0].Removed != x.Volume()-104 || r[0].Cost != 10 || r[0].Reading.Used != 10 || c.Last.Used != 11 || c.Models[sol].cost(small) != 5 || c.Counters[1] != 2 {
			t.Fatal(r, c)
		}
	})
	packet.Repairs[0].After = x.Tokens
	if deliver(1, 0) != invalid {
		t.Fatal("accepted invalid correction")
	}
}
func TestPreserveManualModel(t *testing.T) {
	custom := Model{wire.Tokens{Input: 12}, 2, "Pro"}
	c := Config{Models: map[string]Model{sol: custom}}
	c.setModel(astra, Model{wire.Tokens{Input: 125}, 10, "Pro"})
	if c.Models[sol] != custom {
		t.Fatal(c.Models)
	}
}
func TestUpdateDownload(t *testing.T) {
	w := httptest.NewRecorder()
	database(t).handler().ServeHTTP(w, httptest.NewRequest("GET", "/limit-agent.exe", nil))
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), agentEXE) {
		t.Fatal("wrong update")
	}
}

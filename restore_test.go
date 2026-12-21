package main

import (
	"database/sql"
	"monitor/wire"
	"strings"
	"testing"
)

func TestRestorePreservesLiveEvents(t *testing.T) {
	a := database(t)
	boundary := now() - 3600000
	x := sample(boundary-60000, "past", 0)
	y := sample(boundary, "now", 3)
	z := sample(boundary+1000, "latest", 12)
	send(t, a, x, y, z)
	err := a.transaction(func(tx *sql.Tx, c *Config) error {
		if err := c.reset(tx, boundary); err != nil {
			return err
		}
		c.Recovery = &wire.Recovery{Request: "id", Device: 1, From: x.At, Until: boundary, Expires: now() + 60000}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	apply := func(device int, events ...wire.Event) error {
		return a.transaction(func(tx *sql.Tx, c *Config) error {
			return c.restore(tx, device, 0, wire.Packet{Tag: strings.Repeat("a", 64), RecoveryID: "id", Events: events})
		})
	}
	if apply(2, x) == nil || apply(1, x, y) == nil {
		t.Fatal("wrong device or interval")
	}
	bad := x
	bad.ID = "bad"
	bad.Input = -1
	if apply(1, x, bad) == nil {
		t.Fatal("invalid batch")
	}
	check(t, a, func(c *Config, r []Row) {
		if len(r) != 2 || c.Start != boundary {
			t.Fatal(r)
		}
	})
	if err = apply(1, x, x); err != nil {
		t.Fatal(err)
	}
	check(t, a, func(c *Config, r []Row) {
		if len(r) != 3 || c.First.Used != 0 || c.Last.Used != 12 || c.Pending != nil || c.Start != x.At || c.Recovery != nil {
			t.Fatal(c, r)
		}
	})
}

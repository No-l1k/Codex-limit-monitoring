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

func TestArchiveRestoreAllDevicesAndRetention(t *testing.T) {
	a := database(t)
	boundary := now() - 3600000
	x := sample(boundary-60000, "past", 0)
	y := sample(boundary, "now", 3)
	send(t, a, x, y)
	err := a.transaction(func(tx *sql.Tx, c *Config) error {
		if err := c.insertEvent(tx, 2, x, true); err != nil {
			return err
		}
		if err := c.reset(tx, boundary); err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO archive VALUES(1,'expired',?,'{}')", now()-15*day); err != nil {
			return err
		}
		c.Recovery = &wire.Recovery{Request: "archive", From: x.At, Until: boundary, Expires: now() + 60000}
		return c.previewArchive(tx)
	})
	if err != nil {
		t.Fatal(err)
	}
	check(t, a, func(c *Config, r []Row) {
		v := c.previewHistory()
		if len(r) != 1 || !v.Ready || v.Count != 2 || v.Tokens != 2*x.Volume() {
			t.Fatal(v, r)
		}
	})
	send(t, a, sample(boundary+1000, "latest", 12))
	if err = a.transaction(func(tx *sql.Tx, c *Config) error { return c.restoreArchive(tx) }); err != nil {
		t.Fatal(err)
	}
	if err = a.transaction(func(tx *sql.Tx, c *Config) error { return c.restoreArchive(tx) }); err != invalid {
		t.Fatal("replayed request")
	}
	check(t, a, func(c *Config, r []Row) {
		if len(r) != 4 || c.First.Used != 0 || c.Last.Used != 12 || c.Start != x.At || c.Archive != nil {
			t.Fatal(c, r)
		}
	})
	var count int
	if err = a.db.QueryRow("SELECT count(*) FROM archive").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

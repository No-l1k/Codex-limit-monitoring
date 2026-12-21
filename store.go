package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	_ "modernc.org/sqlite"
	"monitor/wire"
	"time"
)

const day int64 = 86400000

func secret() string         { return rand.Text() }
func digest(s string) string { b := sha256.Sum256([]byte(s)); return hex.EncodeToString(b[:]) }
func now() int64             { return time.Now().UnixMilli() }

var invalid = errors.New("Проверьте введённые данные")
var denied = errors.New("Нет доступа")

type Model struct {
	wire.Tokens
	Percent float64
	Source  string
}

func (m Model) cost(t wire.Tokens) float64 {
	if m.Volume() == 0 {
		return 0
	}
	return m.Percent * (float64(t.Volume()) / float64(m.Volume()))
}

type Sample struct {
	wire.Reading
	At int64
}
type Drop struct{ Before, After Sample }
type Period struct {
	ID, Start, BaseAt int64
	Last, First       *Sample
	Pending           *Drop
}
type Config struct {
	Archive *preview     `json:",omitempty"`
	Stage   *wire.Packet `json:",omitempty"`
	Period
	Tag, Salt string
	Models    map[string]Model
	Counters  map[int]int
	Recovery  *wire.Recovery
}
type App struct {
	db     *sql.DB
	origin string
}

func open(path, origin string) (*App, error) {
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	_, e = db.Exec(`PRAGMA busy_timeout=5000;
 PRAGMA journal_mode=WAL;
 CREATE TABLE IF NOT EXISTS settings(id INTEGER PRIMARY KEY, body TEXT);
 CREATE TABLE IF NOT EXISTS devices(id INTEGER PRIMARY KEY, name TEXT, keyhash TEXT DEFAULT '', since INTEGER DEFAULT 0, issue TEXT DEFAULT '');
 INSERT OR IGNORE INTO devices(id,name) VALUES(1,'Компьютер 1'),(2,'Компьютер 2'),(3,'Компьютер 3'),(4,'Компьютер 4');
 CREATE TABLE IF NOT EXISTS links(id INTEGER PRIMARY KEY AUTOINCREMENT, hash TEXT UNIQUE, owner INTEGER);
 CREATE TABLE IF NOT EXISTS sessions(hash TEXT PRIMARY KEY, link INTEGER, expires INTEGER);
 CREATE TABLE IF NOT EXISTS codes(hash TEXT PRIMARY KEY, device INTEGER UNIQUE, expires INTEGER);
 CREATE TABLE IF NOT EXISTS events(device INTEGER, id TEXT, at INTEGER, body TEXT, PRIMARY KEY(device,id));
 CREATE TABLE IF NOT EXISTS archive(device INTEGER, id TEXT, at INTEGER, body TEXT, PRIMARY KEY(device,id));
 CREATE INDEX IF NOT EXISTS archive_time ON archive(at);
 CREATE INDEX IF NOT EXISTS timeline ON events(at);`)
	if e != nil {
		return nil, e
	}
	b, _ := json.Marshal(Config{Period: Period{ID: 1, Start: now()}, Salt: secret(), Models: map[string]Model{
		"gpt-6.3-astra": {wire.Tokens{Input: 13352887, Cached: 12990332, Output: 43310}, 0.95, "Plus × 10"},
		"gpt-6.2-sol":   {},
	}})
	_, e = db.Exec("INSERT OR IGNORE INTO settings VALUES(1,?)", string(b))
	return &App{db, origin}, e
}
func (a *App) owner() (string, error) {
	token := secret()
	tx, e := a.db.Begin()
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("DELETE FROM links WHERE owner=1"); e != nil {
		return "", e
	}
	if _, e = tx.Exec("INSERT INTO links(hash,owner) VALUES(?,1)", digest(token)); e != nil {
		return "", e
	}
	return a.origin + "/#" + token, tx.Commit()
}

type Row struct {
	wire.Event
	Device  int
	Removed int64 `json:",omitempty"`
	Cost    float64
	Unknown bool
}

func list(tx *sql.Tx, c *Config) ([]Row, error) {
	rows, e := tx.Query("SELECT device,body FROM events ORDER BY at,id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		var r Row
		var b []byte
		if e = rows.Scan(&r.Device, &b); e != nil {
			return nil, e
		}
		var stored storedEvent
		if e = json.Unmarshal(b, &stored); e != nil {
			return nil, e
		}
		r.Event = stored.Event
		r.Removed = stored.Removed
		m := c.Models[r.Model]
		r.Cost = m.cost(r.Tokens)
		r.Unknown = r.Volume() > 0 && m.Volume() == 0
		out = append(out, r)
	}
	return out, rows.Err()
}
func (c *Config) observe(s Sample, detect bool) {
	if c.Last != nil && s.At <= c.Last.At {
		return
	}
	if detect && c.Last != nil && s.Used < c.Last.Used && c.Pending == nil {
		c.Pending = &Drop{*c.Last, s}
	}
	if c.First == nil && s.At >= c.BaseAt {
		c.First = &s
	}
	c.Last = &s
}

// Keep the post-boundary suffix, including uploads received before confirmation.
func (c *Config) reset(tx *sql.Tx, at int64) error {
	if at <= c.Start || at > now() {
		return invalid
	}
	if _, err := tx.Exec("INSERT OR REPLACE INTO archive SELECT device,id,at,body FROM events WHERE at>=? AND at<?", now()-retention, at); err != nil {
		return err
	}
	if _, e := tx.Exec("DELETE FROM events WHERE at<?", at); e != nil {
		return e
	}
	c.clearRecovery()
	c.Period = Period{ID: c.ID + 1, Start: at, BaseAt: at}
	rows, e := list(tx, c)
	if e != nil {
		return e
	}
	for _, r := range rows {
		if r.Reading != nil && r.Reading.End > at {
			c.observe(Sample{*r.Reading, r.At}, false)
		}
	}
	return nil
}
func (c *Config) roll(tx *sql.Tx) error {
	if c.Recovery != nil && (c.Pending != nil || c.Recovery.Expires <= now()) {
		c.clearRecovery()
	}
	if c.Pending == nil && c.Last != nil && c.Last.End <= now() {
		return c.reset(tx, c.Last.End)
	}
	return nil
}
func (a *App) transaction(fn func(*sql.Tx, *Config) error) error {
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var b []byte
	var c Config
	if e = tx.QueryRow("SELECT body FROM settings WHERE id=1").Scan(&b); e != nil {
		return e
	}
	if e = json.Unmarshal(b, &c); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM archive WHERE at<?", now()-retention); e != nil {
		return e
	}
	if e = c.roll(tx); e != nil {
		return e
	}
	if e = fn(tx, &c); e != nil {
		return e
	}
	next, e := json.Marshal(c)
	if e != nil {
		return e
	}
	if string(next) != string(b) {
		if _, e = tx.Exec("UPDATE settings SET body=? WHERE id=1", string(next)); e != nil {
			return e
		}
	}
	return tx.Commit()
}

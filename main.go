package main

import (
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"io/fs"
	"log"
	"monitor/wire"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

//go:embed all:web/dist
var assets embed.FS

//go:embed bin/limit-agent.exe
var agentEXE []byte

//go:embed bin/limit-agent.sig
var agentRelease []byte

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
func main() {
	origin := strings.TrimSuffix(env("ORIGIN", "http://127.0.0.1:8080"), "/")
	u, e := url.Parse(origin)
	if e != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "127.0.0.1") {
		log.Fatal("Invalid ORIGIN")
	}
	a, e := open(env("DB", "limit.db"), origin)
	if e != nil {
		log.Fatal(e)
	}
	if len(os.Args) > 1 && os.Args[1] == "owner" {
		link, e := a.owner()
		if e != nil {
			log.Fatal(e)
		}
		fmt.Println(link)
		return
	}
	s := http.Server{Addr: env("LISTEN", "127.0.0.1:8080"), Handler: a.handler(), ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	log.Print("Limit Monitor ", origin)
	log.Fatal(s.ListenAndServe())
}
func (a *App) handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Compress(4))
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			next.ServeHTTP(w, r)
		})
	})
	r.Post("/api/v1/{action}", a.api)
	r.Get("/limit-agent.sig", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		w.Write(agentRelease)
	})
	r.Get("/limit-agent.exe", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="LimitMonitor-Update.exe"`)
		w.Write(agentEXE)
	})
	root, _ := fs.Sub(assets, "web/dist")
	r.Handle("/*", http.FileServer(http.FS(root)))
	return r
}

type Request struct {
	AcceptUnverified    bool
	Token, Name, Action string
	Device, Link        int
	Period, At          int64
	Model               Model
	Packet              wire.Packet
}
type Device struct {
	ID             int
	Name           string
	Connected      bool
	CounterVersion int
	Removed        int64
	Issue          string
}
type View struct {
	Period
	Now         int64
	PeriodFirst *Sample
	BeforeToday *Sample
	Owner       bool
	Models      map[string]Model
	Devices     []Device
	Links       []int
	Rows        []Row
	Recovery    *preview
}

func (a *App) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	op := chi.URLParam(r, "action")
	if op != "enroll" && op != "send" && op != "recover" && (r.Header.Get("Origin") != a.origin || r.Header.Get("X-Limit") != "1") {
		http.Error(w, "Запрос отклонён", 403)
		return
	}
	var q Request
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&q) != nil {
		http.Error(w, "Ошибка формата", 400)
		return
	}
	var result any = struct{}{}
	var cookie string
	e := a.transaction(func(tx *sql.Tx, c *Config) error {
		exec := func(query string, args ...any) error { _, err := tx.Exec(query, args...); return err }
		switch op {
		case "invite", "download":
			var name string
			var expires int64
			if tx.QueryRow("SELECT name,expires FROM codes JOIN devices ON devices.id=codes.device WHERE hash=? AND expires>?", digest(q.Token), now()).Scan(&name, &expires) != nil {
				return denied
			}
			result = struct {
				Name    string
				Expires int64
			}{name, expires}
			return nil
		case "login":
			var link int
			if tx.QueryRow("SELECT id FROM links WHERE hash=?", digest(q.Token)).Scan(&link) != nil {
				return denied
			}
			cookie = secret()
			if e := exec("DELETE FROM sessions WHERE expires<?", now()); e != nil {
				return e
			}
			return exec("INSERT INTO sessions VALUES(?,?,?)", digest(cookie), link, now()+30*day)
		case "enroll":
			var id int
			if tx.QueryRow("SELECT device FROM codes WHERE hash=? AND expires>?", digest(q.Token), now()).Scan(&id) != nil {
				return denied
			}
			if e := exec("DELETE FROM codes WHERE device=?", id); e != nil {
				return e
			}
			if c.Recovery != nil && c.Recovery.Device == id {
				c.clearRecovery()
			}
			delete(c.Counters, id)
			key := secret()
			result = wire.Enrollment{Key: key, Salt: c.Salt}
			return exec("UPDATE devices SET keyhash=?,since=?,issue='' WHERE id=?", digest(key), now(), id)
		case "send", "recover":
			var id int
			var since int64
			if tx.QueryRow("SELECT id,since FROM devices WHERE keyhash=?", digest(q.Token)).Scan(&id, &since) != nil {
				return denied
			}
			if op == "recover" {
				if c.Recovery == nil || c.Recovery.Device != id || c.Tag == "" || q.Packet.Tag != c.Tag {
					return denied
				}
				return c.stageHistory(since, q.Packet)
			}
			if err := c.ingest(tx, id, since, q.Packet); err != nil {
				return err
			}
			if c.Recovery != nil && c.Recovery.Device == id && c.Stage == nil && c.Tag != "" && c.Tag == q.Packet.Tag {
				result = c.Recovery
			}
			return nil
		}
		session, err := r.Cookie("lm")
		if err != nil {
			return denied
		}
		var owner bool
		if tx.QueryRow("SELECT owner FROM links JOIN sessions ON link=links.id WHERE sessions.hash=? AND expires>?", digest(session.Value), now()).Scan(&owner) != nil {
			return denied
		}
		if op == "logout" {
			return exec("DELETE FROM sessions WHERE hash=?", digest(session.Value))
		}
		if op == "view" {
			v := View{Period: c.Period, Now: now(), Owner: owner, Models: c.Models, Links: []int{}}
			for i := 1; i <= 4; i++ {
				d := Device{ID: i, CounterVersion: c.Counters[i]}
				if e := tx.QueryRow("SELECT name,keyhash!='',issue FROM devices WHERE id=?", i).Scan(&d.Name, &d.Connected, &d.Issue); e != nil {
					return e
				}
				v.Devices = append(v.Devices, d)
			}
			if owner {
				v.Recovery = c.previewHistory()
				rs, e := tx.Query("SELECT id FROM links WHERE owner=0 ORDER BY id")
				if e != nil {
					return e
				}
				for rs.Next() {
					var id int
					if e = rs.Scan(&id); e != nil {
						rs.Close()
						return e
					}
					v.Links = append(v.Links, id)
				}
				rs.Close()
			}
			v.Rows, err = list(tx, c)
			const moscowOffset = 3 * 3600000
			midnight := (v.Now+moscowOffset)/day*day - moscowOffset
			for i := range v.Rows {
				row := &v.Rows[i]
				// Rows are chronological. A correction moves First for reconciliation
				// but must not move the calibration baseline, even on existing databases.
				if v.PeriodFirst == nil && row.Reading != nil {
					v.PeriodFirst = &Sample{*row.Reading, row.At}
				}
				if row.Reading != nil && row.At < midnight {
					v.BeforeToday = &Sample{*row.Reading, row.At}
				}
				v.Devices[row.Device-1].Removed += row.Removed
				row.ID = ""
				row.Session = row.Session[:min(12, len(row.Session))]
				row.Reading = nil
			}
			result = v
			return err
		}
		if !owner {
			return denied
		}
		q.Name = strings.TrimSpace(q.Name)
		if len(q.Name) > 120 {
			return invalid
		}
		switch op {
		case "link":
			token := secret()
			result = a.origin + "/#" + token
			return exec("INSERT INTO links(hash,owner) VALUES(?,0)", digest(token))
		case "unlink":
			return exec("DELETE FROM links WHERE id=? AND owner=0", q.Link)
		case "model":
			m := q.Model
			if (q.Period != 0 && q.Period != c.ID) || c.Pending != nil || q.Name == "" || !m.Valid() || m.Volume() == 0 || m.Percent <= 0 || m.Percent > 100 || m.Source == "" || len(m.Source) > 100 {
				return invalid
			}
			c.setModel(q.Name, m)
			return nil
		case "recovery":
			if q.Period != c.ID || c.Pending != nil {
				return invalid
			}
			if q.Action == "apply" || q.Action == "cancel" {
				if c.Recovery == nil || q.Token != c.Recovery.Request {
					return invalid
				}
				if q.Action == "apply" {
					if c.Recovery.Device == 0 {
						return c.restoreArchive(tx)
					}
					if c.Stage == nil || c.Stage.Issue != "" || c.Stage.Unverified > 0 && !q.AcceptUnverified {
						return invalid
					}
					var since int64
					if tx.QueryRow("SELECT since FROM devices WHERE id=? AND keyhash!=''", c.Recovery.Device).Scan(&since) != nil {
						return invalid
					}
					return c.restore(tx, c.Recovery.Device, since, *c.Stage)
				}
				c.clearRecovery()
				return nil
			}
			if q.Action != "request" || q.At >= c.Start || q.At < now()-retention || c.Recovery != nil {
				return invalid
			}
			c.Recovery = &wire.Recovery{Device: q.Device, From: q.At, Until: c.Start, Expires: now() + 3600000, Request: secret(), ReviewHistory: true}
			if q.Device == 0 {
				return c.previewArchive(tx)
			}
			var since int64
			if tx.QueryRow("SELECT since FROM devices WHERE id=? AND keyhash!=''", q.Device).Scan(&since) != nil || since >= c.Start {
				return invalid
			}
			return nil
		case "reset":
			if q.Period != c.ID {
				return invalid
			}
			if q.Action == "ignore" && c.Pending != nil {
				c.BaseAt = c.Pending.After.At
				c.First = &c.Pending.After
				c.Pending = nil
				return c.roll(tx)
			}
			if q.Action == "manual" || q.Action == "confirm" && c.Pending != nil && q.At > c.Pending.Before.At {
				return c.reset(tx, q.At)
			}
			return invalid
		}
		if q.Device < 1 || q.Device > 4 {
			return invalid
		}
		switch op {
		case "rename":
			if q.Name != "" {
				return exec("UPDATE devices SET name=? WHERE id=?", q.Name, q.Device)
			}
		case "revoke":
			if c.Recovery != nil && c.Recovery.Device == q.Device {
				c.clearRecovery()
			}
			delete(c.Counters, q.Device)
			if e := exec("DELETE FROM codes WHERE device=?", q.Device); e != nil {
				return e
			}
			return exec("UPDATE devices SET keyhash='',issue='' WHERE id=?", q.Device)
		case "code":
			token := secret()
			result = token
			return exec("INSERT OR REPLACE INTO codes VALUES(?,?,?)", digest(token), q.Device, now()+900000)
		}
		return invalid
	})
	if e != nil {
		switch {
		case errors.Is(e, denied):
			http.Error(w, e.Error(), 401)
		case errors.Is(e, invalid):
			http.Error(w, e.Error(), 400)
		default:
			log.Print(e)
			http.Error(w, "Ошибка сервера", 500)
		}
		return
	}
	if op == "download" {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="LimitMonitor-Setup.exe"`)
		w.Write(agentEXE)
		w.Write(wire.Setup{Server: a.origin, Code: q.Token}.Footer())
		return
	}
	if cookie != "" {
		http.SetCookie(w, &http.Cookie{Name: "lm", Value: cookie, HttpOnly: true, Secure: strings.HasPrefix(a.origin, "https:"), SameSite: http.SameSiteStrictMode, Path: "/", MaxAge: 2592000})
	}
	json.NewEncoder(w).Encode(result)
}

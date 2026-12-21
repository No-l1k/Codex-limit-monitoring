package main

import (
	"bytes"
	"encoding/json"
	"monitor/wire"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Run against the built Windows server, with an isolated home and database.
func TestBuiltServer(t *testing.T) {
	if os.Getenv("LIMIT_INTEGRATION") != "1" {
		t.Skip("requires built server")
	}
	bin, err := filepath.Abs("../bin/limit.exe")
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	origin := "http://" + addr
	root := testRoot(t)
	cmd := func(args ...string) *exec.Cmd {
		x := exec.Command(bin, args...)
		x.Dir = root
		x.Env = append(os.Environ(), "ORIGIN="+origin, "LISTEN="+addr, "DB="+filepath.Join(root, "test.db"))
		return x
	}
	link, err := cmd("owner").Output()
	if err != nil {
		t.Fatal(err)
	}
	server := cmd()
	if err = server.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { server.Process.Kill(); server.Wait() }()
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: 3 * time.Second}
	for i := 0; i < 50; i++ {
		res, e := client.Get(origin)
		if e == nil {
			res.Body.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	api := func(action string, body, out any) {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", origin+"/api/v1/"+action, bytes.NewReader(b))
		req.Header.Set("Origin", origin)
		req.Header.Set("X-Limit", "1")
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(action, res.Status)
		}
		if e = json.NewDecoder(res.Body).Decode(out); e != nil {
			t.Fatal(e)
		}
	}
	api("login", map[string]string{"Token": strings.TrimPrefix(strings.TrimSpace(string(link)), origin+"/#")}, &struct{}{})
	var code string
	api("code", map[string]int{"Device": 1}, &code)
	s := State{Server: origin}
	if err = post(origin, "enroll", code, wire.Packet{}, &s.Enrollment); err != nil {
		t.Fatal(err)
	}
	if err = post(origin, "enroll", code, wire.Packet{}, &wire.Enrollment{}); err == nil {
		t.Fatal("code reused")
	}
	s.Start = time.Now().UnixMilli()
	if err = s.scan(root, true); err != nil {
		t.Fatal(err)
	}
	raw := strings.NewReplacer("2026-01-01T00:00:00Z", time.Now().UTC().Format(time.RFC3339Nano), "2026-01-01T00:00:01Z", time.Now().UTC().Format(time.RFC3339Nano), "1767302400", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10), "astra", "gpt-6.3-astra").Replace(meta + context + count(100) + count(150))
	put(t, filepath.Join(root, "synthetic.jsonl"), raw)
	path := filepath.Join(root, "state.json")
	if err = s.sync(root, path); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash after delivery but before the cursor was saved.
	s.Files = nil
	if err = s.sync(root, path); err != nil {
		t.Fatal(err)
	}
	var view struct {
		Last *wire.Reading
		Rows []struct {
			wire.Tokens
			Cost    float64
			Project string
		}
	}
	api("view", struct{}{}, &view)
	if view.Last == nil || view.Last.Used != 10 || len(view.Rows) != 2 || view.Rows[0].Project != "demo" || view.Rows[0].Volume()+view.Rows[1].Volume() != 155 || view.Rows[1].Cost <= 0 {
		t.Fatal(view)
	}

	// Simulate an existing cursor and original delivery from a legacy agent.
	for _, cur := range s.Files {
		cur.Checked = false
	}
	put(t, filepath.Join(root, "synthetic.jsonl"), withLast(raw))
	// Old cursor includes the complete first record with its last_token_usage.
	s.Files[tag(s.Salt, filepath.Join(root, "synthetic.jsonl"))].Offset = int64(len(withLast(raw)))
	if err = s.sync(root, path); err != nil {
		t.Fatal(err)
	}
	api("view", struct{}{}, &view)
	if len(view.Rows) != 2 || view.Rows[0].Volume()+view.Rows[1].Volume() != 62 || view.Last.Used != 10 {
		t.Fatal(view)
	}

	var info struct{ ID, Now int64 }
	api("view", struct{}{}, &info)
	api("reset", map[string]any{"Period": info.ID, "Action": "manual", "At": info.Now}, &struct{}{})
	api("view", struct{}{}, &info)
	// A refresh of auth.json after the historical interval used to block recovery.
	stamp := time.Now()
	if err = os.Chtimes(filepath.Join(filepath.Dir(root), "auth.json"), stamp, stamp); err != nil {
		t.Fatal(err)
	}
	api("recovery", map[string]any{"Period": info.ID, "Device": 1, "Action": "request", "At": s.Start - 1000}, &struct{}{})
	if err = s.sync(root, path); err != nil {
		t.Fatal(err)
	}
	var staged struct {
		Recovery struct {
			Request    string
			Unverified int
			Count      int
			Tokens     int64
		}
		Rows []wire.Event
	}
	api("view", struct{}{}, &staged)
	if len(staged.Rows) != 0 || staged.Recovery.Unverified != 2 || staged.Recovery.Count != 2 || staged.Recovery.Tokens != 62 {
		t.Fatal(staged)
	}
	api("recovery", map[string]any{"Period": info.ID, "Action": "apply", "AcceptUnverified": true, "Token": staged.Recovery.Request}, &struct{}{})
	if post(origin, "recover", s.Key, wire.Packet{Tag: s.Tag, RecoveryID: staged.Recovery.Request}, nil) == nil {
		t.Fatal("request reused")
	}
	api("view", struct{}{}, &view)
	if len(view.Rows) != 2 || view.Rows[0].Volume()+view.Rows[1].Volume() != 62 || view.Last.Used != 10 {
		t.Fatal(view)
	}
}

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const meta = `{"timestamp":"2026-01-01T00:00:00Z","type":"session_meta","payload":{"id":"realID","creator_account_id":"realAccount","cwd":"C:\\private\\demo","originator":"Codex Desktop","source":"vscode"}}` + "\n"
const context = `{"timestamp":"2026-01-01T00:00:00Z","type":"turn_context","payload":{"model":"astra"}}` + "\n"

func count(i int) string {
	return fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:01Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":%d,"cached_input_tokens":1,"output_tokens":5,"reasoning_output_tokens":3}},"rate_limits":{"limit_id":"codex","plan_type":"pro","secondary":{"window_minutes":10080,"used_percent":10,"resets_at":1767302400}}}}`+"\n", i)
}
func put(t *testing.T, path, data string) {
	t.Helper()
	if e := os.WriteFile(path, []byte(data), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestIncremental(t *testing.T) {
	root := testRoot(t)
	s := State{}
	put(t, filepath.Join(root, "old.jsonl"), meta+context+count(1))
	scan := func(initial bool) {
		t.Helper()
		if e := s.scan(root, initial); e != nil {
			t.Fatal(e)
		}
	}
	scan(true)
	f := filepath.Join(root, "new.jsonl")
	data := meta + context + count(100) + count(100) + strings.Replace(context, "astra", "sol", 1) + count(125)
	put(t, f, strings.TrimSuffix(data, "\n"))
	scan(false)
	if len(s.Queue) != 2 || s.Queue[0].Reading.Used != 10 || s.Queue[0].Volume() != 105 || s.Queue[1].Volume() != 0 {
		t.Fatal(s.Queue)
	}
	put(t, f, data)
	scan(false)
	scan(false)
	if len(s.Queue) != 3 || s.Queue[2].Model != "sol" || s.Queue[2].Volume() != 25 || s.Queue[2].Project != "demo" {
		t.Fatal(s.Queue)
	}
	b, _ := json.Marshal(s.Queue)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "real") {
		t.Fatal("private fields leaked")
	}
	s.Paused = true
	data += count(160)
	put(t, f, data)
	scan(false)
	s.Paused = false
	put(t, f, data+count(180)+count(4))
	scan(false)
	if len(s.Queue) != 5 || s.Queue[3].Volume() != 20 || !s.Queue[4].Gap || s.Queue[4].Volume() != 0 {
		t.Fatal(s.Queue)
	}
}
func TestIgnore(t *testing.T) {
	for _, data := range []string{strings.Replace(meta, "realAccount", "", 1) + context + count(1), meta + context + strings.Replace(count(1), "pro", "plus", 1), strings.Replace(meta, "vscode", "subagent", 1) + context + count(1)} {
		s := State{}
		root := testRoot(t)
		put(t, filepath.Join(root, "skip.jsonl"), data)
		if e := s.scan(root, false); e != nil || len(s.Queue) > 0 {
			t.Fatal(e, s.Queue)
		}
	}
}
func TestRetry(t *testing.T) {
	ok := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !ok {
			w.WriteHeader(503)
		}
	}))
	defer server.Close()
	root := testRoot(t)
	s := State{Server: server.URL}
	path := filepath.Join(root, "state.json")
	put(t, filepath.Join(root, "test.jsonl"), meta+context+count(100))
	if e := s.sync(root, path); e == nil {
		t.Fatal("expected network error")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var restored State
	if e = json.Unmarshal(b, &restored); e != nil || len(restored.Queue) != 1 {
		t.Fatal(e)
	}
	ok = true
	if e = restored.sync(root, path); e != nil || len(restored.Queue) != 0 {
		t.Fatal(e)
	}
}

func TestProLitePrimaryWeek(t *testing.T) {
	root := testRoot(t)
	s := State{}
	event := strings.NewReplacer(`"pro"`, `"prolite"`, `"secondary":`, `"secondary":null,"primary":`, `"used_percent":10`, `"used_percent":0`).Replace(count(100))
	put(t, filepath.Join(root, "chat.jsonl"), meta+context+event+strings.Replace(event, "10080", "300", 1))
	scanNow(t, &s, root)
	if len(s.Queue) != 1 || s.Queue[0].Reading == nil || s.Queue[0].Reading.Used != 0 || s.Queue[0].Volume() != 105 || s.Tag == "" {
		t.Fatal(s.Queue)
	}
}

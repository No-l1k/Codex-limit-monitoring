package main

import (
	"encoding/json"
	"monitor/wire"
	"path/filepath"
	"strings"
	"testing"
)

func withLast(line string) string {
	return strings.Replace(line, `"info":{`, `"info":{"last_token_usage":{"input_tokens":10,"cached_input_tokens":1,"output_tokens":2},`, 1)
}
func TestInheritedCounter(t *testing.T) {
	root := testRoot(t)
	file := filepath.Join(root, "new.jsonl")
	raw := meta + context + withLast(count(100)) + withLast(count(100)) + withLast(count(125))
	put(t, file, raw)
	s := State{}
	if err := s.scan(root, false); err != nil {
		t.Fatal(err)
	}
	if len(s.Queue) != 3 || s.Queue[0].Volume() != 12 || s.Queue[1].Volume() != 0 || s.Queue[2].Volume() != 25 {
		t.Fatal(s.Queue)
	}
	c := s.Files[tag("", file)]
	c.Checked = false
	first := s.Queue[0]
	s.Queue = nil
	if err := s.scan(root, false); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(s)
	var restart State
	if err := json.Unmarshal(b, &restart); err != nil {
		t.Fatal(err)
	}
	if err := restart.scan(root, false); err != nil {
		t.Fatal(err)
	}
	if len(restart.Queue) != 0 || len(restart.Repairs) != 1 || restart.Repairs[0] != (wire.Repair{ID: first.ID, At: first.At, Before: wire.Tokens{Input: 100, Cached: 1, Output: 5}, After: first.Tokens}) {
		t.Fatal(restart.Repairs)
	}
}

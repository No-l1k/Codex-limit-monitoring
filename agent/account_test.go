package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testRoot(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "sessions")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	loginAs(t, root, "realAccount", 0)
	return root
}
func loginAs(t *testing.T, root, account string, at int) {
	t.Helper()
	path := filepath.Join(filepath.Dir(root), "auth.json")
	put(t, path, fmt.Sprintf(`{"tokens":{"account_id":%q,"access_token":"sensitive_test_value"}}`, account))
	stamp := time.Date(2026, 1, 1, 0, 0, at, 0, time.UTC)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
}
func appendCount(t *testing.T, root string, n, at int) {
	t.Helper()
	f, e := os.OpenFile(filepath.Join(root, "chat.jsonl"), os.O_APPEND|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if _, e = f.WriteString(strings.Replace(count(n), "00:00:01Z", fmt.Sprintf("00:00:%02dZ", at), 1)); e != nil {
		t.Fatal(e)
	}
}
func scanNow(t *testing.T, s *State, root string) {
	t.Helper()
	if e := s.scan(root, false); e != nil {
		t.Fatal(e)
	}
}
func TestProSwitchInSameChat(t *testing.T) {
	root := testRoot(t)
	s := State{}
	put(t, filepath.Join(root, "chat.jsonl"), meta+context+count(100))
	scanNow(t, &s, root)
	id := s.Tag
	loginAs(t, root, "anotherPro", 2)
	appendCount(t, root, 600, 3)
	scanNow(t, &s, root)
	if len(s.Queue) != 1 || s.Tag != id || s.Issue != otherAccount {
		t.Fatal("foreign usage or status")
	}
	loginAs(t, root, "realAccount", 4)
	appendCount(t, root, 610, 5)
	scanNow(t, &s, root)
	if len(s.Queue) != 2 || s.Queue[1].Volume() != 10 || s.Issue != "" {
		t.Fatal("missed resume or counted other account")
	}
	b, _ := json.Marshal(s)
	for _, key := range []string{"sensitive_test_value", "anotherPro", "realAccount"} {
		if strings.Contains(string(b), key) {
			t.Fatal("private data in state")
		}
	}
}
func TestSwitchBetweenScans(t *testing.T) {
	root := testRoot(t)
	s := State{}
	put(t, filepath.Join(root, "chat.jsonl"), meta+context+count(10))
	scanNow(t, &s, root)
	loginAs(t, root, "anotherPro", 2)
	appendCount(t, root, 1000, 3)
	loginAs(t, root, "realAccount", 4)
	appendCount(t, root, 1020, 5)
	scanNow(t, &s, root)
	if len(s.Queue) != 2 || s.Queue[1].Volume() != 20 || !s.Queue[1].Gap {
		t.Fatal("unobserved switch billed")
	}
}
func TestNoActiveAccount(t *testing.T) {
	root := testRoot(t)
	s := State{}
	put(t, filepath.Join(root, "chat.jsonl"), meta+context+count(10))
	p := filepath.Join(filepath.Dir(root), "auth.json")
	if e := os.Remove(p); e != nil {
		t.Fatal(e)
	}
	scanNow(t, &s, root)
	if len(s.Queue) > 0 || s.Tag != "" || s.Issue != noAccount {
		t.Fatal("account missing")
	}
	put(t, p, "{")
	appendCount(t, root, 900, 2)
	scanNow(t, &s, root)
	if s.Tag != "" || s.Issue != noAccount {
		t.Fatal("malformed identity")
	}
	loginAs(t, root, "realAccount", 3)
	appendCount(t, root, 930, 4)
	scanNow(t, &s, root)
	if len(s.Queue) != 1 || s.Queue[0].Volume() != 30 || s.Issue != "" {
		t.Fatal("bad recovery")
	}
}
func TestChangedDuringRead(t *testing.T) {
	root := testRoot(t)
	s := State{}
	put(t, filepath.Join(root, "chat.jsonl"), meta+context+count(10))
	scanNow(t, &s, root)
	appendCount(t, root, 300, 3)
	calls := 0
	e := s.checkedScan(root, func(root, salt string) identity {
		calls++
		if calls == 2 {
			loginAs(t, root, "anotherPro", 4)
		}
		return activeIdentity(root, salt)
	})
	if e != nil || len(s.Queue) != 1 || s.Issue != changedAccount {
		t.Fatal("unstable scan lost previous events or admitted uncertain readings")
	}
}
func TestForeignChatCannotBind(t *testing.T) {
	root := testRoot(t)
	s := State{}
	put(t, filepath.Join(root, "chat.jsonl"), strings.Replace(meta, "realAccount", "anotherPro", 1)+context+count(200))
	scanNow(t, &s, root)
	if s.Tag != "" || len(s.Queue) != 0 {
		t.Fatal("bound using stale chat")
	}
}

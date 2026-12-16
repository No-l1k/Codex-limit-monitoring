package main

import (
	"monitor/wire"
	"os"
	"path/filepath"
	"testing"
)

func TestSetupCopy(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "Setup (2).exe")
	cfg := wire.Setup{Server: "https://example.org:8443", Code: "unique"}
	base := "MZ-test-body-without-token"
	if e := os.WriteFile(file, append([]byte(base), cfg.Footer()...), 0600); e != nil {
		t.Fatal(e)
	}
	got, _, e := setupInfo(file)
	if e != nil || got != cfg {
		t.Fatal("missing invitation", e)
	}
	dst := filepath.Join(dir, "Тестовая папка", "LimitMonitor", "limit-agent.exe")
	if e = os.MkdirAll(filepath.Dir(dst), 0700); e != nil {
		t.Fatal(e)
	}
	if e = copyProgram(file, dst); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(dst)
	if e != nil || string(b) != base {
		t.Fatal("invitation retained")
	}
	if copyProgram(file, dst) == nil {
		t.Fatal("existing file overwritten")
	}
}

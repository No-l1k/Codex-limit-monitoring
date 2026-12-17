package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"monitor/wire"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSignedUpdates(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	data := []byte("new")
	rel := wire.Release{Version: 3, Digest: sha256.Sum256(data)}
	rel.Signature = ed25519.Sign(key, rel.Message())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/limit-agent.sig" {
			json.NewEncoder(w).Encode(rel)
			return
		}
		w.Write(data)
	}))
	defer srv.Close()
	check := func(version string) ([]byte, error) { return checkRelease(srv.URL, hex.EncodeToString(pub), version) }
	if b, e := check("2"); e != nil || !bytes.Equal(b, data) {
		t.Fatal(e)
	}
	for _, v := range []string{"3", "4"} {
		if b, e := check(v); e != nil || b != nil {
			t.Fatal(v, e)
		}
	}
	data = []byte("tampered")
	if _, e := check("2"); e == nil {
		t.Fatal("modified file")
	}
	rel.Version++
	if _, e := check("2"); e == nil {
		t.Fatal("modified manifest")
	}
}

func TestRunningUpdate(t *testing.T) {
	if os.Getenv("LM_TEST_CHILD") == "yes" {
		time.Sleep(20 * time.Second)
		return
	}
	folder := filepath.Join(t.TempDir(), "LimitMonitor")
	if e := os.Mkdir(folder, 0700); e != nil {
		t.Fatal(e)
	}
	dst := filepath.Join(folder, "limit-agent.exe")
	src, _ := os.Executable()
	if e := copyProgram(src, dst); e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command(dst, "-test.run=^TestRunningUpdate$")
	cmd.Env = append(os.Environ(), "LM_TEST_CHILD=yes")
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	if e := replaceAgent(dst, []byte("new"), func(string) error { return nil }); e != nil {
		t.Fatal(e)
	}
	dst = filepath.Join(folder, "nested", "LimitMonitor", "limit-agent.exe")
	if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, dst, "new")
	if e := replaceAgent(dst, []byte("bad"), func(string) error { return errors.New("failed") }); e == nil {
		t.Fatal("expected failure")
	}
	b, e := os.ReadFile(dst)
	if e != nil || string(b) != "new" {
		t.Fatal("rollback failed", e)
	}
}

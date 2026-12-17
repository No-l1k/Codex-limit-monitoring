// Build and sign on the release machine. Only the public key goes into the binary.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"monitor/wire"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
func main() {
	root, e := os.UserConfigDir()
	must(e)
	dir := filepath.Join(root, "LimitMonitorBuild")
	must(os.MkdirAll(dir, 0700))
	name := filepath.Join(dir, "release.seed")
	seed, e := os.ReadFile(name)
	if os.IsNotExist(e) {
		seed = make([]byte, ed25519.SeedSize)
		_, e = rand.Read(seed)
		must(e)
		f, e := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		must(e)
		_, e = f.Write(seed)
		must(e)
		must(f.Close())
		fmt.Println("Created signing key. Keep a private backup of", name)
	} else {
		must(e)
	}
	if len(seed) != ed25519.SeedSize {
		log.Fatal("invalid signing seed")
	}
	key := ed25519.NewKeyFromSeed(seed)
	version := time.Now().UnixMilli()
	flags := fmt.Sprintf("-H windowsgui -s -w -X main.updateKey=%x -X main.buildID=%d", []byte(key.Public().(ed25519.PublicKey)), version)
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", flags, "-o", "bin/limit-agent.exe", "./agent")
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	must(cmd.Run())
	data, e := os.ReadFile("bin/limit-agent.exe")
	must(e)
	release := wire.Release{Version: version, Digest: sha256.Sum256(data)}
	release.Signature = ed25519.Sign(key, release.Message())
	b, e := json.Marshal(release)
	must(e)
	must(os.WriteFile("bin/limit-agent.sig", b, 0644))
}

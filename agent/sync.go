package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"monitor/wire"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"time"
)

func validServer(s string) bool {
	u, e := url.Parse(s)
	return e == nil && u.Host != "" && u.User == nil && u.Path == "" && u.RawQuery == "" && u.Fragment == "" && (u.Scheme == "https" || u.Scheme == "http" && u.Hostname() == "127.0.0.1")
}
func post(server, op, token string, p wire.Packet, out any) error {
	if !validServer(server) {
		return errors.New("Требуется HTTPS")
	}
	body, _ := json.Marshal(struct {
		Token  string
		Packet wire.Packet
	}{token, p})
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Post(server+"/api/v1/"+op, "application/json", bytes.NewReader(body))
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if op == "enroll" && res.StatusCode == http.StatusUnauthorized {
		return errors.New("Приглашение истекло или уже использовано. Попросите новую ссылку и скачайте установщик заново.")
	}
	if res.StatusCode != 200 {
		return errors.New("Сервер отклонил запрос " + res.Status)
	}
	if out != nil && res.ContentLength != 0 {
		return json.NewDecoder(res.Body).Decode(out)
	}
	return nil
}
func (s *State) save(path string) error {
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	if e = os.WriteFile(path+".tmp", b, 0600); e != nil {
		return e
	}
	return os.Rename(path+".tmp", path)
}
func (s *State) sync(root, path string) error {
	if s.Paused {
		return nil
	}
	if s.Issue == "Не удалось прочитать журналы" {
		s.Issue = ""
	}
	if e := s.scan(root, false); e != nil {
		s.Issue = "Не удалось прочитать журналы"
	}
	sort.SliceStable(s.Queue, func(i, j int) bool { return s.Queue[i].At < s.Queue[j].At })
	if e := s.save(path); e != nil {
		return e
	}
	for {
		n := min(len(s.Queue), 300)
		// Send repairs only once their original events are on the server.
		k := 0
		if n == len(s.Queue) {
			k = min(300, len(s.Repairs))
		}
		p := wire.Packet{CounterVersion: 2, Repairs: s.Repairs[:k], Tag: s.Tag, Issue: s.Issue, Events: s.Queue[:n]}
		var request wire.Recovery
		if e := post(s.Server, "send", s.Key, p, &request); e != nil {
			return e
		}
		if n == 0 && k == 0 {
			return s.prepareHistory(root, request)
		}
		s.Queue = s.Queue[n:]
		s.Repairs = s.Repairs[k:]
		if e := s.save(path); e != nil {
			return e
		}
		if len(s.Queue) == 0 && len(s.Repairs) == 0 {
			return s.prepareHistory(root, request)
		}
	}
}
func logs() string {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		user, _ := os.UserHomeDir()
		home = filepath.Join(user, ".codex")
	}
	return filepath.Join(home, "sessions")
}

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	noAccount      = "Аккаунт не подтверждён — учёт приостановлен"
	otherAccount   = "Другой аккаунт — учёт приостановлен"
	changedAccount = "Смена аккаунта во время проверки"
	uncertainUsage = "Пропуск данных при проверке аккаунта"
)

type identity struct {
	hash     string
	modified int64
}

// Read only the account identifier into a typed field. No token material
// belongs in the state, upload, diagnostics or logs.
func activeIdentity(root, salt string) identity {
	file, err := os.Open(filepath.Join(filepath.Dir(filepath.Clean(root)), "auth.json"))
	if err != nil {
		return identity{}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return identity{}
	}
	var auth struct {
		Tokens struct {
			Account string `json:"account_id"`
		}
	}
	if json.NewDecoder(file).Decode(&auth) != nil || strings.TrimSpace(auth.Tokens.Account) == "" {
		return identity{}
	}
	return identity{tag(salt, auth.Tokens.Account), info.ModTime().UnixNano()}
}

func (s *State) scan(root string, initial bool) error {
	if initial {
		return s.readLogs(root, true)
	}
	return s.checkedScan(root, activeIdentity)
}

func (s *State) checkedScan(root string, lookup func(string, string) identity) error {
	before := lookup(root, s.Salt)
	repairs := len(s.Repairs)
	oldTag, queued := s.Tag, len(s.Queue)
	switch s.Issue {
	case otherAccount, noAccount, changedAccount, uncertainUsage, "Другой аккаунт Pro":
		s.Issue = ""
	}
	s.active = before.hash
	// A -> B -> A can happen entirely between two scans or while the agent
	// is offline. The last rewrite is the earliest defensible boundary.
	s.verifiedFrom = before.modified/int64(time.Millisecond) + 1
	err := s.readLogs(root, false)
	s.active = ""
	s.verifiedFrom = 0
	after := lookup(root, s.Salt)
	if before == after {
		for _, c := range s.checking {
			c.Checked = true
		}
	} else {
		s.Repairs = s.Repairs[:repairs]
	}
	s.checking = nil
	switch {
	case before != after:
		s.PendingGap = s.PendingGap || len(s.Queue) > queued
		s.Queue = s.Queue[:queued]
		s.Tag = oldTag
		s.Issue = changedAccount
	case before.hash == "":
		s.Issue = noAccount
	case oldTag != "" && before.hash != oldTag:
		s.Issue = otherAccount
	case s.PendingGap && s.Issue == "":
		s.Issue = uncertainUsage
	}
	return err
}

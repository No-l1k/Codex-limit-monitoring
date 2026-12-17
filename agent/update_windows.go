package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"io"
	"monitor/wire"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var updateKey, buildID string

func fetchRelease(url string, max int64) ([]byte, error) {
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, max+1))
	if int64(len(b)) > max {
		return nil, errors.New("update too large")
	}
	return b, err
}

func checkRelease(server, key, version string) ([]byte, error) {
	pub, err := hex.DecodeString(key)
	if !validServer(server) || err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("invalid update configuration")
	}
	current, err := strconv.ParseInt(version, 10, 64)
	if err != nil {
		return nil, err
	}
	b, err := fetchRelease(server+"/limit-agent.sig", 4096)
	if err != nil {
		return nil, err
	}
	var r wire.Release
	if json.Unmarshal(b, &r) != nil || !ed25519.Verify(pub, r.Message(), r.Signature) {
		return nil, errors.New("invalid signature")
	}
	if r.Version <= current {
		return nil, nil
	}
	b, err = fetchRelease(server+"/limit-agent.exe", 32<<20)
	if err != nil {
		return nil, err
	}
	if !r.Matches(b) {
		return nil, errors.New("update hash mismatch")
	}
	return b, nil
}

func installedPath(path string) bool {
	return filepath.IsAbs(path) && !strings.HasPrefix(path, `\\`) && strings.EqualFold(filepath.Base(filepath.Dir(path)), "LimitMonitor") && strings.EqualFold(filepath.Base(path), "limit-agent.exe")
}

func replaceAgent(path string, data []byte, start func(string) error) error {
	if !installedPath(path) {
		return errors.New("Не найдена папка агента")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("Не найден установленный агент")
	}
	f, err := os.CreateTemp(filepath.Dir(path), "update-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	old := path + ".previous"
	if err = os.Rename(path, old); err != nil {
		return err
	}
	if err = os.Rename(tmp, path); err == nil {
		err = start(path)
	}
	if err != nil {
		return errors.Join(err, os.Rename(old, path))
	}
	return nil
}
func restartAgent(path string) error {
	return exec.Command(path, "--updated").Start()
}

// The pre-update agent has no IPC. Wait for the user to exit it normally.
func initialUpdate(src string) {
	target := filepath.Join(dir, "limit-agent.exe")
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if val, _, err := k.GetStringValue("LimitMonitor"); err == nil && installedPath(strings.Trim(val, "\"")) {
			target = strings.Trim(val, "\"")
		}
	}
	if _, err := os.Stat(state); err != nil {
		msg("На этом ПК нет подключения. Используйте приглашение владельца.", 16)
		return
	}
	if _, err := os.Stat(target); err != nil {
		folder, err := choosePath()
		if err != nil || folder == "" {
			return
		}
		target = filepath.Join(folder, "limit-agent.exe")
	}
	if !msg("Обновить "+target+" и включить автоматическую установку подписанных версий с вашего сервера?\n\nЕсли агент работает, выберите «Выход» в трее, затем нажмите «Да». Подключение и история сохранятся.", windows.MB_YESNO) {
		return
	}
	handle, err := windows.CreateMutex(nil, false, ptr(agentMutex))
	if handle != 0 {
		defer windows.CloseHandle(handle)
	}
	if err != nil {
		msg("Выберите «Выход» в меню агента и запустите обновление ещё раз.", 16)
		return
	}
	data, err := os.ReadFile(src)
	if err == nil {
		err = replaceAgent(target, data, restartAgent)
	}
	if err != nil {
		msg("Ошибка обновления. "+err.Error(), 16)
	}
}

const agentMutex = `Local\LimitMonitorAgent`

func acquireAgent(wait bool) (windows.Handle, error) {
	for i := 0; ; i++ {
		h, err := windows.CreateMutex(nil, false, ptr(agentMutex))
		if err == nil {
			return h, nil
		}
		if h != 0 {
			windows.CloseHandle(h)
		}
		if !wait || i >= 150 || !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return 0, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

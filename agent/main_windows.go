package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/getlantern/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"monitor/wire"
)

var dir = filepath.Join(os.Getenv("LOCALAPPDATA"), "LimitMonitor")
var exe = filepath.Join(dir, "limit-agent.exe")
var state = filepath.Join(dir, "state.json")

func ptr(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func msg(s string, style uint32) bool {
	n, _ := windows.MessageBox(0, ptr(s), ptr("Limit Monitor"), style)
	return n == 6
}
func startup(on bool) error {
	k, _, e := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if e != nil {
		return e
	}
	defer k.Close()
	if on {
		return k.SetStringValue("LimitMonitor", `"`+exe+`"`)
	}
	e = k.DeleteValue("LimitMonitor")
	if errors.Is(e, registry.ErrNotExist) {
		return nil
	}
	return e
}
func install(server, code string) error {
	if _, e := os.Stat(state); e == nil {
		return errors.New("Агент уже установлен. Сначала удалите его через трей.")
	}
	folder, e := choosePath()
	if e != nil || folder == "" {
		return e
	}
	exe = filepath.Join(folder, "limit-agent.exe")
	if !validServer(server) {
		return errors.New("Проверьте адрес сервера")
	}
	if !msg("Установить в "+folder+" и подключить к "+server+"?\n\nАгент локально сверяет ID аккаунта из auth.json и журналов. На сервер передаются псевдоним аккаунта, счётчики токенов, названия проектов и недельный процент Pro. Агент запустится при входе в Windows и будет автоматически устанавливать подписанные обновления с этого сервера. Это можно отключить в трее.", windows.MB_YESNO) {
		return nil
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	src, e := os.Executable()
	if e != nil {
		return e
	}
	if e = os.MkdirAll(folder, 0700); e != nil {
		return e
	}
	if e = copyProgram(src, exe); e != nil {
		return e
	}
	saved := false
	defer func() {
		if !saved {
			os.Remove(exe)
		}
	}()
	s := State{Server: server}
	if e = post(server, "enroll", code, wire.Packet{}, &s.Enrollment); e != nil {
		return e
	}
	s.Start = time.Now().UnixMilli()
	if e = s.scan(logs(), true); e != nil && !os.IsNotExist(e) {
		return e
	}
	if e = s.save(state); e != nil {
		return e
	}
	saved = true
	if e = startup(true); e != nil {
		return e
	}
	if e = exec.Command(exe).Start(); e != nil {
		return e
	}
	msg("Агент установлен и запущен. Значок находится в системном трее. Для начала учёта откройте новый чат Pro.", windows.MB_ICONINFORMATION)
	return nil
}
func icon() []byte {
	im := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			d := (x-16)*(x-16) + (y-16)*(y-16)
			if d < 240 {
				im.Set(x, y, color.RGBA{31, 35, 41, 255})
			}
			if d < 195 && d > 75 && (x >= 16 || y >= 16) {
				im.Set(x, y, color.RGBA{94, 211, 182, 255})
			}
		}
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	h := []byte{0, 0, 1, 0, 1, 0, 32, 32, 0, 0, 1, 0, 32, 0, 0, 0, 0, 0, 22, 0, 0, 0}
	binary.LittleEndian.PutUint32(h[14:], uint32(b.Len()))
	return append(h, b.Bytes()...)
}
func uninstall() error {
	self, e := os.Executable()
	if e != nil {
		return e
	}
	if !strings.EqualFold(filepath.Base(self), "limit-agent.exe") || !strings.EqualFold(filepath.Base(filepath.Dir(self)), "LimitMonitor") {
		return errors.New("Запустите установленную копию агента")
	}
	if e := startup(false); e != nil {
		return e
	}
	for _, p := range []string{state + ".tmp", state} {
		if e := os.Remove(p); e != nil && !os.IsNotExist(e) {
			return e
		}
	}
	// The executable is locked until exit. Delete only the fixed installation files.
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-Command", `$f=$env:LM_SELF; $d=Split-Path -LiteralPath $f; for($i=0;$i -lt 20;$i++){Start-Sleep -Milliseconds 500; if(!(Test-Path -LiteralPath $f)){break}; Remove-Item -LiteralPath $f -ErrorAction SilentlyContinue}; foreach($p in @($d,(Join-Path $env:LOCALAPPDATA LimitMonitor))){if((Test-Path -LiteralPath $p) -and !(Get-ChildItem -LiteralPath $p -Force)){[IO.Directory]::Delete($p)}}`)
	cmd.Env = append(os.Environ(), "LM_SELF="+self)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Dir = os.TempDir()
	return cmd.Start()
}
func main() {
	if len(os.Args) == 1 {
		src, e := os.Executable()
		if e != nil {
			return
		}
		conf, _, e := setupInfo(src)
		if e != nil {
			msg("Установщик повреждён. Скачайте его ещё раз.", 16)
			return
		}
		if conf.Code == "" && strings.HasPrefix(strings.ToLower(filepath.Base(src)), "limitmonitor-update") {
			initialUpdate(src)
			return
		}
		if conf.Code != "" {
			if e = install(conf.Server, conf.Code); e != nil {
				msg(e.Error(), 16)
			}
			return
		}
	}
	if len(os.Args) == 4 && os.Args[1] == "install" {
		if e := install(strings.TrimSuffix(os.Args[2], "/"), os.Args[3]); e != nil {
			msg(e.Error(), 16)
		}
		return
	}
	updated := len(os.Args) == 2 && os.Args[1] == "--updated"
	handle, e := acquireAgent(updated)
	if e != nil {
		return
	}
	defer windows.CloseHandle(handle)
	b, e := os.ReadFile(state)
	var s State
	if e != nil || json.Unmarshal(b, &s) != nil || !validServer(s.Server) {
		msg("Попросите владельца панели прислать ссылку для установки.", 0)
		return
	}
	if path, err := os.Executable(); err == nil && installedPath(path) {
		exe = path
		if updated {
			os.Remove(path + ".previous")
		}
	}
	systray.Run(func() { tray(&s) }, func() {})
}
func tray(s *State) {
	systray.SetIcon(icon())
	systray.SetTooltip("Limit Monitor")
	status := systray.AddMenuItem("Подключение…", "")
	status.Disable()
	open := systray.AddMenuItem("Открыть панель", "")
	syncNow := systray.AddMenuItem("Синхронизировать сейчас", "")
	pause := systray.AddMenuItem("Пауза", "")
	k, _ := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE)
	_, _, err := k.GetStringValue("LimitMonitor")
	k.Close()
	auto := systray.AddMenuItemCheckbox("Автозапуск", "", err == nil)
	updates := systray.AddMenuItemCheckbox("Автообновление", "", !s.DisableUpdates)
	check := systray.AddMenuItem("Проверить обновления", "")
	quit := systray.AddMenuItem("Выход", "")
	remove := systray.AddMenuItem("Удалить агент", "")
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	refresh := func() {
		if s.Paused {
			syncNow.Disable()
			pause.SetTitle("Продолжить")
			status.SetTitle("На паузе")
			return
		}
		pause.SetTitle("Пауза")
		syncNow.Enable()
		if e := s.sync(logs(), state); e != nil {
			status.SetTitle("Ошибка синхронизации")
		} else if s.Issue != "" {
			status.SetTitle(s.Issue)
		} else if s.Tag == "" {
			status.SetTitle("Ожидание нового чата Pro")
		} else {
			status.SetTitle("Учёт включён · " + time.Now().Format("15:04"))
		}
	}
	refresh()
	type result struct {
		data   []byte
		err    error
		manual bool
	}
	done := make(chan result, 1)
	busy := false
	runCheck := func(manual bool) {
		if busy || (!manual && (s.DisableUpdates || s.Paused)) {
			return
		}
		path, err := os.Executable()
		if err != nil || !installedPath(path) || updateKey == "" {
			check.SetTitle("Обновление недоступно")
			return
		}
		busy = true
		check.SetTitle("Проверяем обновления…")
		go func(server string) {
			data, err := checkRelease(server, updateKey, buildID)
			done <- result{data, err, manual}
		}(s.Server)
	}
	poll := time.NewTicker(30 * time.Minute)
	defer poll.Stop()
	runCheck(false)
	for {
		select {
		case <-updates.ClickedCh:
			s.DisableUpdates = !s.DisableUpdates
			if err := s.save(state); err != nil {
				s.DisableUpdates = !s.DisableUpdates
				msg(err.Error(), 16)
				continue
			}
			if s.DisableUpdates {
				updates.Uncheck()
			} else {
				updates.Check()
				runCheck(false)
			}
		case <-poll.C:
			runCheck(false)
		case <-check.ClickedCh:
			runCheck(true)
		case r := <-done:
			busy = false
			check.SetTitle("Проверить обновления")
			if !r.manual && (s.DisableUpdates || s.Paused) {
				continue
			}
			if r.err != nil {
				check.SetTitle("Ошибка обновления · повторить")
				continue
			}
			if r.data == nil {
				check.SetTitle("Версия актуальна · проверить")
				continue
			}
			if err := replaceAgent(exe, r.data, restartAgent); err != nil {
				check.SetTitle("Ошибка установки · повторить")
				continue
			}
			systray.Quit()
			return
		case <-tick.C:
			refresh()
		case <-syncNow.ClickedCh:
			refresh()
		case <-open.ClickedCh:
			windows.ShellExecute(0, ptr("open"), ptr(s.Server), nil, nil, 1)
		case <-pause.ClickedCh:
			if !s.Paused {
				refresh()
			} else {
				if e := s.scan(logs(), false); e != nil {
					msg(e.Error(), 16)
					continue
				}
				s.SkipUntil = time.Now().UnixMilli()
			}
			s.Paused = !s.Paused
			if e := s.save(state); e != nil {
				msg(e.Error(), 16)
			}
			refresh()
		case <-auto.ClickedCh:
			if e := startup(!auto.Checked()); e != nil {
				msg(e.Error(), 16)
			} else if auto.Checked() {
				auto.Uncheck()
			} else {
				auto.Check()
			}
		case <-quit.ClickedCh:
			systray.Quit()
			return
		case <-remove.ClickedCh:
			if msg("Удалить агент, ключ и локальную очередь? Журналы Codex сохранятся.", windows.MB_YESNO) {
				if e := uninstall(); e != nil {
					msg(e.Error(), 16)
				}
				systray.Quit()
				return
			}
		}
	}
}

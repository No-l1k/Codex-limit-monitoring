package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"io"
	"monitor/wire"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"
)

func choosePath() (string, error) {
	answer, e := windows.MessageBox(0, ptr("Установить в папку по умолчанию?\n\n"+dir+"\n\nДа — установить сюда\nНет — выбрать другую папку"), ptr("Limit Monitor · Папка установки"), windows.MB_YESNOCANCEL)
	if e != nil || answer == 2 {
		return "", e
	}
	if answer == 6 {
		return dir, nil
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ole := windows.NewLazySystemDLL("ole32.dll")
	shell := windows.NewLazySystemDLL("shell32.dll")
	hr, _, _ := ole.NewProc("OleInitialize").Call(0)
	if int32(hr) < 0 {
		return "", errors.New("Не удалось открыть выбор папки")
	}
	defer ole.NewProc("OleUninitialize").Call()
	var name, path [260]uint16
	info := struct {
		owner, root     uintptr
		display, title  *uint16
		flags           uint32
		callback, param uintptr
		image           int32
	}{display: &name[0], title: ptr("Выберите папку. Внутри будет создана папка LimitMonitor."), flags: 0x51}
	pid, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&info)))
	if pid == 0 {
		return "", nil
	}
	defer ole.NewProc("CoTaskMemFree").Call(pid)
	ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(pid, uintptr(unsafe.Pointer(&path[0])))
	base := windows.UTF16ToString(path[:])
	if ok == 0 || !filepath.IsAbs(base) || strings.HasPrefix(base, `\\`) {
		return "", errors.New("Выберите локальную папку с правом записи")
	}
	if strings.EqualFold(filepath.Base(base), "LimitMonitor") {
		return base, nil
	}
	return filepath.Join(base, "LimitMonitor"), nil
}
func setupInfo(src string) (wire.Setup, int64, error) {
	f, e := os.Open(src)
	if e != nil {
		return wire.Setup{}, 0, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return wire.Setup{}, 0, e
	}
	return wire.ReadSetup(f, st.Size())
}
func copyProgram(src, dst string) error {
	_, size, e := setupInfo(src)
	if e != nil {
		return e
	}
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if e != nil {
		return e
	}
	_, e = io.CopyN(out, in, size)
	closeErr := out.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		os.Remove(dst)
	}
	return e
}

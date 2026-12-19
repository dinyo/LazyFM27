package main

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const fmProcessName = "fm.exe"

func replaceFile(source, target string) error {
	from, err := windows.UTF16PtrFromString(source)
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING)
}

func (a *App) FMStatus() (object, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "fm.exe") {
			return object{"running": true}, nil
		}
	}
	return object{"running": false}, nil
}

// GoToPlayerScreen opens the exact player's profile through the live plugin.
func (a *App) GoToPlayerScreen(id uint32) (object, error) {
	if id == 0 || id == ^uint32(0) {
		return nil, errors.New("invalid player ID")
	}
	window, err := fmWindow()
	if err != nil {
		return nil, err
	}
	user32 := windows.NewLazySystemDLL("user32.dll")
	user32.NewProc("ShowWindow").Call(uintptr(window), 9) // SW_RESTORE
	focused, _, _ := user32.NewProc("SetForegroundWindow").Call(uintptr(window))
	if focused == 0 {
		return nil, errors.New("could not bring Football Manager to the foreground")
	}
	if err := requestPlayerScreen(id); err != nil {
		return nil, err
	}
	return object{"ok": true}, nil
}

func fmWindow() (windows.HWND, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var pid uint32
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), fmProcessName) {
			pid = entry.ProcessID
			break
		}
	}
	if pid == 0 {
		return 0, errors.New("Football Manager is not running")
	}
	var target windows.HWND
	callback := windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var windowPID uint32
		handle := windows.HWND(hwnd)
		windows.GetWindowThreadProcessId(handle, &windowPID)
		if target == 0 && windowPID == pid && windows.IsWindowVisible(handle) {
			target = handle
		}
		// Returning zero makes EnumWindows report failure, potentially with a
		// stale last-error value (such as "invalid argument"). Finish enumerating
		// normally while retaining the first matching window.
		return 1
	})
	if err := windows.EnumWindows(callback, nil); err != nil {
		return 0, err
	}
	if target == 0 {
		return 0, errors.New("could not find the Football Manager window")
	}
	return target, nil
}

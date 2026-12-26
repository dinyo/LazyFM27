package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) holidayPreference() string {
	return filepath.Join(a.dataDir, "last-game-folder.txt")
}

func holidayConfig(folder string) (string, error) {
	if filepath.IsAbs(folder) {
		if info, err := os.Stat(filepath.Join(folder, "fm.exe")); err == nil && info.Mode().IsRegular() {
			return filepath.Join(folder, "BepInEx", "config", "fm27holidaycredit.cfg"), nil
		}
	}
	return "", errors.New("Select a folder containing fm.exe")
}

func (a *App) Browse() (string, error) {
	folder, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Select Football Manager 27 folder"})
	if err != nil || folder == "" {
		return "", err
	}
	if _, err := holidayConfig(folder); err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := writeLocal(a.holidayPreference(), []byte(folder)); err != nil {
		return "", err
	}
	return "Game folder saved.", nil
}

// Keep the existing plugin's section names, comments and line endings.
func holidaySettings(text string, change *bool) (string, bool) {
	lines := strings.Split(text, "\n")
	section := ""
	experimental := -1
	credit, blocked, found := false, false, false
	for i, line := range lines {
		part := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(part, "[") && strings.HasSuffix(part, "]") {
			section = strings.ToLower(part[1:len(part)-1])
			if section == "experimental" {
				experimental = i
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		active := strings.EqualFold(strings.TrimSpace(value), "true")
		switch section + "." + strings.ToLower(strings.TrimSpace(key)) {
		case "experimental.testholidaycredit":
			found, credit = true, active
			if change != nil {
				active = *change
			}
		case "general.enabled", "experimental.blockhumanteamcontrolchanged":
			blocked = blocked || active
			if change == nil || !*change {
				continue
			}
			active = false
		default:
			continue
		}
		if change != nil {
			lines[i] = key + "= " + strconv.FormatBool(active)
			if strings.HasSuffix(line, "\r") {
				lines[i] += "\r"
			}
		}
	}
	if change == nil {
		return text, credit && !blocked
	}
	if !found && *change {
		if experimental < 0 {
			lines = append(lines, "[Experimental]\r")
			experimental = len(lines) - 1
		}
		eol := "\n"
		if strings.HasSuffix(lines[experimental], "\r") {
			eol = "\r\n"
		}
		lines[experimental] = strings.TrimSuffix(lines[experimental], "\r") + eol + "TestHolidayCredit = true" + strings.TrimSuffix(eol, "\n")
	}
	return strings.Join(lines, "\n"), *change
}

func (a *App) Dashboard() (object, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	state, err := a.FMStatus()
	if err != nil {
		return nil, err
	}
	state["folder"], state["credit"], state["configFound"] = nil, false, false
	state["pressConferenceCredit"] = false
	state["dllStatus"] = "DLL · Select game"
	raw, err := os.ReadFile(a.holidayPreference()) // last selected game folder, inside the app data dir
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return nil, err
	}
	folder := strings.TrimSpace(string(raw))
	path, err := holidayConfig(folder)
	if err != nil {
		state["startupError"] = err.Error()
		return state, nil
	}
	state["folder"] = folder
	a.pluginStatus(folder, state)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return nil, err
	}
	state["configFound"] = true
	_, state["credit"] = holidaySettings(string(data), nil)
	_, state["pressConferenceCredit"] = pressConferenceSettings(string(data), nil)
	return state, nil
}

func pressConferenceSettings(text string, change *bool) (string, bool) {
	lines := strings.Split(text, "\n")
	section := ""
	experimental := -1
	credit, found := false, false
	for i, line := range lines {
		part := strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if strings.HasPrefix(part, "[") && strings.HasSuffix(part, "]") {
			section = strings.ToLower(part[1 : len(part)-1])
			if section == "experimental" {
				experimental = i
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || section+"."+strings.ToLower(strings.TrimSpace(key)) != "experimental.creditpressconference" {
			continue
		}
		found, credit = true, strings.EqualFold(strings.TrimSpace(value), "true")
		if change == nil {
			continue
		}
		lines[i] = key + "= " + strconv.FormatBool(*change)
		if strings.HasSuffix(line, "\r") {
			lines[i] += "\r"
		}
	}
	if change == nil {
		return text, credit
	}
	if !found && *change {
		if experimental < 0 {
			lines = append(lines, "[Experimental]")
			experimental = len(lines) - 1
		}
		eol := "\n"
		if strings.HasSuffix(lines[experimental], "\r") {
			eol = "\r\n"
		}
		lines[experimental] = strings.TrimSuffix(lines[experimental], "\r") + eol + "CreditPressConference = true" + strings.TrimSuffix(eol, "\n")
	}
	return strings.Join(lines, "\n"), *change
}

func (a *App) SetCredit(enabled bool) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	folder, err := a.readyFolder()
	if err != nil {
		return "", err
	}
	path, err := holidayConfig(folder)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	output, _ := holidaySettings(string(data), &enabled)
	if err := writeLocal(path, []byte(output)); err != nil {
		return "", err
	}
	return "Holiday settings saved.", nil
}

func (a *App) SetPressConferenceCredit(enabled bool) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	folder, err := a.readyFolder()
	if err != nil {
		return "", err
	}
	path, err := holidayConfig(folder)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	output, _ := pressConferenceSettings(string(data), &enabled)
	if err := writeLocal(path, []byte(output)); err != nil {
		return "", err
	}
	return "Press conference settings saved.", nil
}

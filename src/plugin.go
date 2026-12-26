package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A release must pin the reviewed BepInEx plugin independently of the game.
// Never accept the previous 27.1.1 proxy as a 27.2.1 plugin.
var pluginSHA256 string
var allowUnverifiedPluginReplace = "true"

const game2721 = "56F41570FC37EF339E31FA95646B5247C1C3D7FE2AEA69F701A43D17783EB0E5"
const pluginName = "LazyFM27.dll"
const instantResult100 = "920FDC8C0D249A83A4E15424B19883D2710186EEEF292E3F38F6B53ED82690EE"
const holiday110 = "12E8A267F4454DF0D3B48CB0649A8F114F21BF2B197B7E577B320A5B9510384D"
const holiday111 = "E79E767880F586E6E2C2097254461EF43697BF9706224A53BE0BEB9C99A28B1F"

func previousPlugin(path string) (string, string) {
	if matchesFile(path, holiday111) {
		return "1.1.1", holiday111
	}
	if matchesFile(path, holiday110) {
		return "1.1.0", holiday110
	}
	if matchesFile(path, instantResult100) {
		return "1.0.0", instantResult100
	}
	return "", ""
}

func matchesFile(path, hash string) bool {
	if len(hash) != 64 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return err == nil && strings.EqualFold(fmt.Sprintf("%x", h.Sum(nil)), hash)
}

func pluginHash(path string) string {
	if len(pluginSHA256) == 64 {
		return pluginSHA256
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func pluginPaths(folder string) (string, string) {
	exe, _ := os.Executable()
	source := filepath.Join(filepath.Dir(exe), pluginName)
	if _, err := os.Stat(source); err != nil {
		devSource := filepath.Join("build", "bin", pluginName)
		if _, devErr := os.Stat(devSource); devErr == nil {
			source = devSource
		}
	}
	return source, filepath.Join(folder, "BepInEx", "plugins", "LazyFM27", pluginName)
}

// Called under App.mu. Avoid hashing the large game image on every UI poll.
func (a *App) pluginStatus(folder string, state object) {
	game := filepath.Join(folder, "fm_Data", "Plugins", "x86_64", "game_plugin.dll")
	info, err := os.Stat(game)
	if err == nil && (a.gameFile == nil || !os.SameFile(a.gameFile, info) || !a.gameFile.ModTime().Equal(info.ModTime()) || a.gameFile.Size() != info.Size()) {
		a.gameOK = matchesFile(game, game2721)
		a.gameFile = info
	}
	if err != nil || !a.gameOK {
		state["dllStatus"] = "DLL · Unsupported game"
		state["startupError"] = "Select the supported Steam installation of FM 27.2.1."
		return
	}
	source, target := pluginPaths(folder)
	state["dllPath"] = target
	expectedHash := pluginHash(source)
	if _, err := os.Stat(filepath.Join(folder, "BepInEx", "core", "BepInEx.Unity.IL2CPP.dll")); err != nil {
		state["dllStatus"] = "27.2.1 · Loader missing"
		state["startupError"] = "BepInEx IL2CPP is required."
		return
	}
	if matchesFile(target, expectedHash) {
		state["dllStatus"], state["ready"] = "27.2.1 · DLL installed", true
		return
	}
	state["dllStatus"] = "27.2.1 · DLL missing"
	version, _ := previousPlugin(target)
	update := version != ""
	if update {
		state["dllStatus"], state["updateAvailable"] = "DLL "+version+" · Update required", true
	}
	_, targetErr := os.Lstat(target)
	devUpdate := targetErr == nil && !update && allowUnverifiedPluginReplace == "true"
	if devUpdate {
		state["dllStatus"], state["updateAvailable"] = "27.2.1 · Update required", true
	}
	if !os.IsNotExist(targetErr) && !update && !devUpdate {
		state["dllStatus"] = "27.2.1 · DLL conflict"
		state["startupError"] = "An unverified plugin occupies the destination. Installation blocked."
	} else if !matchesFile(source, expectedHash) {
		state["startupError"] = "Development plugin DLL is missing or does not match the running app: " + source
	} else if state["running"] == true {
		state["startupError"] = "Close FM27 before installing the plugin."
	} else {
		state["payloadAvailable"] = true
		state["startupError"] = "Install the LazyFM27 BepInEx plugin to unlock the workspace."
	}
}

func (a *App) selectedPlugin() (string, object, error) {
	raw, err := os.ReadFile(a.holidayPreference())
	if err != nil {
		return "", nil, err
	}
	folder := strings.TrimSpace(string(raw))
	if _, err := holidayConfig(folder); err != nil {
		return "", nil, err
	}
	state, err := a.FMStatus()
	if err != nil {
		return "", nil, err
	}
	a.pluginStatus(folder, state)
	return folder, state, nil
}

func (a *App) readyFolder() (string, error) {
	folder, state, err := a.selectedPlugin()
	if err != nil {
		return "", err
	}
	if state["ready"] != true {
		return "", errors.New("a verified FM 27.2.1 plugin is required")
	}
	return folder, nil
}

func (a *App) Install(loader bool) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	folder, state, err := a.selectedPlugin()
	if err != nil {
		return "", err
	}
	if loader || state["payloadAvailable"] != true {
		if reason, ok := state["startupError"].(string); ok {
			return "", errors.New(reason)
		}
		return "", errors.New("plugin installation unavailable")
	}
	source, target := pluginPaths(folder)
	if err := installPlugin(source, target, allowUnverifiedPluginReplace == "true"); err != nil {
		return "", err
	}
	return "DLL installed.", nil
}

func installPlugin(source, target string, replaceUnverified bool) error {
	data, err := os.ReadFile(source)
	if err != nil || !strings.EqualFold(fmt.Sprintf("%x", sha256.Sum256(data)), pluginHash(source)) {
		return errors.New("plugin verification failed")
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	if version, hash := previousPlugin(target); version != "" {
		backup := target + "." + version + ".bak"
		if !matchesFile(backup, hash) {
			previous, err := os.ReadFile(target)
			if err != nil || fmt.Sprintf("%X", sha256.Sum256(previous)) != hash {
				return errors.New("installed DLL changed during update")
			}
			if err := createPlugin(backup, previous); err != nil {
				return err
			}
		}
		return writeLocal(target, data)
	}
	if _, err := os.Lstat(target); err == nil {
		if !replaceUnverified {
			return errors.New("an unverified plugin occupies the destination")
		}
		return writeLocal(target, data)
	} else if !os.IsNotExist(err) {
		return err
	}
	return createPlugin(target, data)
}

func createPlugin(target string, data []byte) error {
	f, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

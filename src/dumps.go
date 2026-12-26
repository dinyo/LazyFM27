package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
)

var archiveName = regexp.MustCompile(`^dump-[0-9]+-[0-9]+\.json$`)

func (a *App) OpenDataFolder() error {
	if err := os.MkdirAll(a.dataDir, 0700); err != nil {
		return err
	}
	cmd := exec.Command("explorer.exe", a.dataDir)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// The plugin writes meta first. Avoid decoding the player database for a listing.
func dumpInfo(path string) (object, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	var meta struct{ Manager, MyClub, GameDate, Generated string }
	d := json.NewDecoder(io.LimitReader(f, 1<<20))
	if tok, _ := d.Token(); tok == json.Delim('{') {
		if key, _ := d.Token(); key == "meta" {
			_ = d.Decode(&meta)
		}
	}
	return object{"name": info.Name(), "size": info.Size(), "manager": meta.Manager,
		"club": meta.MyClub, "date": meta.GameDate, "generated": meta.Generated,
		"stamp": fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size())}, nil
}

// writeLocal replaces dump.json atomically, so a hard link retains the old contents.
func (a *App) archiveDump() error {
	path := filepath.Join(a.dataDir, "dump.json")
	info, err := dumpInfo(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	target := filepath.Join(a.dataDir, "dump-"+info["stamp"].(string)+".json")
	if err := os.Link(path, target); err == nil {
		return nil
	} else if errors.Is(err, os.ErrExist) {
		old, e := os.Stat(target)
		current, e2 := os.Stat(path)
		if e == nil && e2 == nil && os.SameFile(old, current) {
			return nil
		}
		return err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return writeLocal(target, data)
}

func (a *App) ListDumps() ([]object, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	rows := []object{}
	files, err := os.ReadDir(a.dataDir)
	if errors.Is(err, os.ErrNotExist) {
		return rows, nil
	}
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		if !file.Type().IsRegular() || (file.Name() != "dump.json" && !archiveName.MatchString(file.Name())) {
			continue
		}
		row, err := dumpInfo(filepath.Join(a.dataDir, file.Name()))
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i]["name"].(string) > rows[j]["name"].(string) })
	return rows, nil
}

func (a *App) DeleteDump(name, stamp string) error {
	if name != "dump.json" && !archiveName.MatchString(name) {
		return errors.New("invalid snapshot name")
	}
	if !a.scan.TryLock() {
		return errors.New("wait for the current scan to finish")
	}
	defer a.scan.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.dataDir, name)
	row, err := dumpInfo(path)
	if err != nil || row["stamp"] != stamp {
		return errors.New("snapshot changed; refresh Settings and retry")
	}
	if name == "dump.json" {
		// Also discard the plugin's staging copy when it is the same scan.
		stage := filepath.Join(a.dataDir, "scout", "dump.json")
		if other, err := dumpInfo(stage); err == nil && row["generated"] != "" &&
			other["generated"] == row["generated"] && other["size"] == row["size"] {
			if err := removeLocal(stage); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	if name == "dump.json" {
		a.invalidateDump()
		if err := removeSnapshotCache(a.dataDir); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) UseDump(name, stamp string) error {
	if name != "dump.json" && !archiveName.MatchString(name) {
		return errors.New("invalid snapshot name")
	}
	if !a.scan.TryLock() {
		return errors.New("wait for the current scan to finish")
	}
	defer a.scan.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	path := filepath.Join(a.dataDir, name)
	row, err := dumpInfo(path)
	if err != nil || row["stamp"] != stamp {
		return errors.New("snapshot changed; refresh Settings and retry")
	}
	if name == "dump.json" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := validateScan(data); err != nil {
		return err
	}
	if err := a.archiveDump(); err != nil {
		return err
	}
	if err := writeLocal(filepath.Join(a.dataDir, "dump.json"), data); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	a.invalidateDump()
	return nil
}

func (a *App) invalidateDump() {
	a.dumpRevision++
	a.domainSnapshot, a.domainPlayers, a.domainHistory, a.scanStatus = nil, nil, nil, nil
	a.domainKey, a.domainRestore, a.domainRestoreKey = "", nil, ""
}

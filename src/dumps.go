package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
)

var archiveName = regexp.MustCompile(`^snapshot-[0-9]+-[0-9]+\.sqlite$`)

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

func dumpInfo(path string) (object, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	meta, counts, err := readSnapshotMetaAndCounts(path)
	if err != nil {
		return nil, err
	}
	return object{
		"name": filepath.Base(path), "size": info.Size(), "manager": stringValue(meta["manager"]),
		"club": stringValue(meta["myClub"]), "date": stringValue(meta["gameDate"]),
		"generated": stringValue(meta["generated"]), "players": counts["players"],
		"staff": counts["staff"], "clubs": counts["clubs"],
		"stamp": fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size()),
	}, nil
}

// archiveDump links the current active database to an immutable archive name.
func (a *App) archiveDump() error {
	path := a.snapshotPath()
	info, err := dumpInfo(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	target := filepath.Join(a.dataDir, "snapshot-"+info["stamp"].(string)+".sqlite")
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
		if !file.Type().IsRegular() || (file.Name() != snapshotDBFile && !archiveName.MatchString(file.Name())) {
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
	if name != snapshotDBFile && !archiveName.MatchString(name) {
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
	stage := filepath.Join(a.dataDir, "scout", "scan.bin")
	if name == snapshotDBFile {
		// A completed scan has already been imported into the active database;
		// remove its staging binary with the active snapshot.
		_ = removeLocal(stage)
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		_ = removeLocal(path + suffix)
	}
	if name == snapshotDBFile {
		a.invalidateDump()
	}
	return nil
}

func (a *App) UseDump(name, stamp string) error {
	if name != snapshotDBFile && !archiveName.MatchString(name) {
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
	if name == snapshotDBFile {
		return nil
	}
	if err := a.archiveDump(); err != nil {
		return err
	}
	active := a.snapshotPath()
	_ = os.Remove(active)
	if err := os.Link(path, active); err != nil {
		data, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if writeErr := writeLocal(active, data); writeErr != nil {
			return writeErr
		}
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	a.invalidateDump()
	// Persisted presets are fingerprinted in the database itself; PrepareSnapshot
	// re-enriches if the active preset differs from the selected archive.
	return nil
}

func (a *App) invalidateDump() {
	a.dumpRevision++
	a.domainSnapshot, a.domainPlayers, a.domainHistory, a.scanStatus = nil, nil, nil, nil
	a.domainKey, a.domainRestore, a.domainRestoreKey = "", nil, ""
	a.domainPresetHash = ""
	a.bumpQueryEpoch()
}

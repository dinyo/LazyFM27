package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type object = map[string]any

type readerStatus struct {
	State    string  `json:"state"`
	Players  int     `json:"players,omitempty"`
	Staff    int     `json:"staff,omitempty"`
	At       string  `json:"at,omitempty"`
	Progress float64 `json:"progress,omitempty"`
	Phase    string  `json:"phase,omitempty"`
	Error    string  `json:"error,omitempty"`
}

type App struct {
	ctx              context.Context
	dataDir          string
	mu               sync.RWMutex
	historyMu        sync.Mutex
	historyCache     map[string]cachedHistory
	scan             sync.Mutex
	dumpRevision     uint64
	gameFile         os.FileInfo
	gameOK           bool
	scanActive       bool
	scanConnected    bool
	scanStatus       *readerStatus
	domainSnapshot   object
	domainPreset     *metaPreset
	domainPresetHash string
	domainPlayers    map[string]object
	domainHistory    object
	domainKey        string
	domainRestore    chan struct{}
	domainRestoreKey string
	domainQueryEpoch uint64
	queryCacheMu     sync.Mutex
	queryCache       map[string][]indexedDomainPlayer
	queryCacheOrder  []string
	clubCacheMu      sync.Mutex
	clubOrderCache   map[string][]any
	clubOrderOrder   []string
	clubFacetsKey    string
	clubFacetsCache  object
	clubRowsMu       sync.Mutex
	clubRowsKey      string
	clubRowsCache    []object
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) Status() object {
	a.mu.Lock()
	defer a.mu.Unlock()
	status := object{"dataDir": a.dataDir, "hasDump": false, "dumpSize": nil, "reader": a.scanStatus, "revision": a.dumpRevision}
	if a.scanActive && a.scanConnected {
		if current, err := a.readScanStatus(); err == nil {
			switch current.State {
			case "scanning":
				a.scanStatus = current
			case "done":
				current.State = "scanning"
				current.Progress = 0.99
				current.Phase = "Publishing snapshot"
				a.scanStatus = current
			case "error":
				current.State = "scanning"
				current.Phase = "Finishing scan"
				a.scanStatus = current
			}
			status["reader"] = a.scanStatus
		}
	}
	if info, err := os.Stat(filepath.Join(a.dataDir, snapshotDBFile)); err == nil && info.Mode().IsRegular() {
		status["hasDump"] = true
		status["dumpSize"] = info.Size()
	}
	return status
}

func (a *App) readScanStatus() (*readerStatus, error) {
	data, err := os.ReadFile(filepath.Join(a.dataDir, "scout", "status.txt"))
	if err != nil {
		return nil, err
	}
	status := &readerStatus{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch key {
		case "state":
			status.State = value
		case "players":
			status.Players, _ = strconv.Atoi(value)
		case "staff":
			status.Staff, _ = strconv.Atoi(value)
		case "at":
			status.At = value
		case "progress":
			status.Progress, _ = strconv.ParseFloat(value, 64)
		case "phase":
			status.Phase = value
		case "error":
			status.Error = value
		}
	}
	if status.State == "" {
		return nil, errors.New("the scan status file is invalid")
	}
	return status, nil
}

func (a *App) ScanGame() (object, error) {
	if !a.scan.TryLock() {
		return object{"started": false}, nil
	}
	a.mu.Lock()
	_, err := a.readyFolder()
	if err == nil {
		a.scanActive = true
		a.scanConnected = false
		a.scanStatus = &readerStatus{State: "scanning", Phase: "Connecting to Football Manager"}
	}
	a.mu.Unlock()
	if err != nil {
		a.scan.Unlock()
		return nil, err
	}
	go func() {
		defer a.scan.Unlock()
		pipe, err := os.OpenFile(`\\.\pipe\LazyFM27.Scout`, os.O_RDWR, 0)
		if err != nil {
			a.finishScan(&readerStatus{State: "error", Error: "scouting plugin unavailable or busy; start FM with the updated DLL and load a career"})
			return
		}
		defer pipe.Close()
		if _, err := pipe.Write([]byte{1}); err != nil {
			a.finishScan(&readerStatus{State: "error", Error: err.Error()})
			return
		}
		a.mu.Lock()
		a.scanConnected = true
		a.mu.Unlock()

		var result [1]byte
		_, scanErr := io.ReadFull(pipe, result[:])
		if scanErr == nil && result[0] == 1 {
			scanErr = a.publishScan(filepath.Join(a.dataDir, "scout", "scan.bin"))
		} else if scanErr == nil {
			scanErr = errors.New("scan failed or incomplete; previous data kept")
		}

		final, statusErr := a.readScanStatus()
		if statusErr != nil || final == nil {
			final = &readerStatus{}
		}
		if scanErr != nil {
			final.State = "error"
			if final.Error == "" {
				final.Error = scanErr.Error()
			}
		} else {
			final.State = "done"
			final.Progress = 1
			final.Phase = "Complete"
			final.Error = ""
		}
		a.finishScan(final)
	}()
	return object{"started": true}, nil
}

func (a *App) finishScan(status *readerStatus) {
	a.mu.Lock()
	a.scanStatus = status
	a.scanActive = false
	a.scanConnected = false
	a.mu.Unlock()
}

func (a *App) publishScan(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dump, err := decodeSnapshotBinary(data)
	if err != nil {
		return err
	}
	if err := validateScanDump(dump); err != nil {
		return err
	}
	a.mu.Lock()
	preset := a.domainPreset
	presetHash := a.domainPresetHash
	revision := a.dumpRevision
	a.mu.Unlock()

	adaptScoutDump(dump)
	enrichDomainClubs(dump)
	for _, key := range []string{"players", "staff", "clubs"} {
		if _, ok := dump[key].([]any); !ok {
			dump[key] = []any{}
		}
	}
	if preset != nil {
		meta := asObject(dump["meta"])
		players := asRows(dump["players"])
		staffRows := asRows(dump["staff"])
		enrichment := newDomainEnrichmentContext(meta)
		enrichment.cacheExpirations(players, staffRows)
		enrichDomainRows(players, func(player object) { enrichPlayerWithContext(player, preset, enrichment) })
		enrichDomainRows(staffRows, func(staff object) { enrichStaffWithContext(staff, enrichment) })
	}
	active := a.snapshotPath()
	if err := writeSnapshotSQLite(active, dump, presetHash); err != nil {
		return err
	}
	a.mu.Lock()
	if revision != a.dumpRevision {
		a.mu.Unlock()
		return errors.New("another snapshot operation is running; try again")
	}
	a.dumpRevision++
	a.domainSnapshot = dump
	a.domainPlayers = nil
	a.domainHistory = nil
	a.domainKey = ""
	if info, err := os.Stat(active); err == nil {
		a.domainKey = fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size())
	}
	a.domainRestore = nil
	a.domainRestoreKey = ""
	a.bumpQueryEpoch()
	a.mu.Unlock()
	if path == filepath.Join(a.dataDir, "scout", "scan.bin") {
		_ = removeLocal(path)
	}
	return nil
}

func validateScan(data []byte) error {
	dump, err := decodeSnapshotBinary(data)
	if err != nil {
		return errors.New("the scouting scan did not produce a valid binary snapshot")
	}
	return validateScanDump(dump)
}

func validateScanDump(dump object) error {
	if dump["complete"] != true {
		return errors.New("the scouting scan is incomplete")
	}
	meta := asObject(dump["meta"])
	if meta == nil || !truthy(meta["generated"]) {
		return errors.New("the scouting scan is missing generation metadata")
	}
	for _, key := range []string{"players", "staff", "clubs"} {
		rows := asRows(dump[key])
		if len(rows) == 0 {
			return errors.New("scouting scan is missing records; previous data kept")
		}
	}
	return nil
}

func (a *App) ClearData() (object, error) {
	a.scan.Lock()
	defer a.scan.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	a.historyCache = nil
	a.invalidateDump()
	files, err := os.ReadDir(a.dataDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, file := range files {
		if file.Type().IsRegular() && (archiveName.MatchString(file.Name()) || strings.HasSuffix(strings.ToLower(file.Name()), ".json")) {
			if err := removeLocal(filepath.Join(a.dataDir, file.Name())); err != nil {
				return nil, err
			}
		}
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		_ = removeLocal(filepath.Join(a.dataDir, snapshotDBFile+suffix))
	}
	if err := removeLocal(filepath.Join(a.dataDir, snapshotDBFile)); err != nil {
		return nil, err
	}
	for _, name := range []string{"scan.bin", "status.txt", "scan.bin.tmp"} {
		if err := removeLocal(filepath.Join(a.dataDir, "scout", name)); err != nil {
			return nil, err
		}
	}
	for _, name := range []string{"diagnostics.txt"} {
		if err := removeLocal(filepath.Join(a.dataDir, name)); err != nil {
			return nil, err
		}
	}
	scoutFiles, _ := os.ReadDir(filepath.Join(a.dataDir, "scout"))
	for _, file := range scoutFiles {
		name := file.Name()
		if file.Type().IsRegular() && (strings.HasSuffix(strings.ToLower(name), ".json") || name == "scan.bin.tmp") {
			_ = removeLocal(filepath.Join(a.dataDir, "scout", name))
		}
	}
	if db, err := a.stateDB(); err == nil {
		_, _ = db.Exec(`DELETE FROM shortlist; DELETE FROM settings; DELETE FROM history_reset; DELETE FROM history_dates; DELETE FROM history_points`)
	}
	return object{"ok": true}, nil
}

func removeLocal(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func writeLocal(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".lazyfm-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return replaceFile(file.Name(), path)
}

func readBounded(input io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(input, limit+1))
	if int64(len(data)) > limit {
		return nil, errors.New("FMF content exceeds 32 MB")
	}
	return data, err
}

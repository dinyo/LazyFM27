package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	fastjson "github.com/goccy/go-json"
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
	domainPlayers    map[string]object
	domainHistory    object
	domainKey        string
	domainRestore    chan struct{}
	domainRestoreKey string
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
	if info, err := os.Stat(filepath.Join(a.dataDir, "dump.json")); err == nil && info.Mode().IsRegular() {
		status["hasDump"] = true
		status["dumpSize"] = info.Size()
	}
	return status
}

func (a *App) readScanStatus() (*readerStatus, error) {
	data, err := os.ReadFile(filepath.Join(a.dataDir, "scout", "status.json"))
	if err != nil {
		return nil, err
	}
	var status readerStatus
	if err := json.Unmarshal(data, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

func (a *App) ReadDumpChunk(offset, total int64, revision uint64) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	file, err := os.Open(filepath.Join(a.dataDir, "dump.json"))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if offset < 0 || offset >= total || total != info.Size() || revision != a.dumpRevision {
		return nil, errors.New("the dump changed while loading; reload the dump")
	}
	data := make([]byte, min(total-offset, 4*1024*1024))
	_, err = file.ReadAt(data, offset)
	return data, err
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
			scanErr = a.publishScan(filepath.Join(a.dataDir, "scout", "dump.json"))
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
	if err := validateScan(data); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := writeLocal(filepath.Join(a.dataDir, "dump.json"), data); err != nil {
		return err
	}
	_ = removeSnapshotCache(a.dataDir)
	a.dumpRevision++
	return nil
}

// Validate the array shape without copying the entire snapshot into RawMessages.
type scanRecords bool

func (r *scanRecords) UnmarshalJSON(data []byte) error {
	*r = len(data) >= 4 && data[0] == '[' && data[1] == '{'
	return nil
}

func validateScan(data []byte) error {
	var dump struct {
		Complete bool `json:"complete"`
		Meta     struct {
			Generated json.RawMessage `json:"generated"`
		} `json:"meta"`
		Players scanRecords `json:"players"`
		Staff   scanRecords `json:"staff"`
		Clubs   scanRecords `json:"clubs"`
	}
	if err := fastjson.Unmarshal(data, &dump); err != nil {
		return errors.New("the scouting scan did not produce a valid player array")
	}
	switch string(dump.Meta.Generated) {
	case "", "null", "false", `""`, "0":
		return errors.New("the scouting scan is missing generation metadata")
	}
	if !dump.Complete {
		return errors.New("the scouting scan is incomplete")
	}
	if !dump.Players || !dump.Staff || !dump.Clubs {
		return errors.New("scouting scan is missing records; previous data kept")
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
		if file.Type().IsRegular() && archiveName.MatchString(file.Name()) {
			if err := removeLocal(filepath.Join(a.dataDir, file.Name())); err != nil {
				return nil, err
			}
		}
	}
	for _, name := range []string{"dump.json", "status.json", "dump.json.tmp"} {
		if err := removeLocal(filepath.Join(a.dataDir, "scout", name)); err != nil {
			return nil, err
		}
	}
	for _, name := range []string{"dump.json", "shortlist.json", "status.json", "diagnostics.txt", "scan-config.json", "lazyfm-native.json", snapshotCacheFile, snapshotCacheManifestFile} {
		if err := removeLocal(filepath.Join(a.dataDir, name)); err != nil {
			return nil, err
		}
	}
	dir := filepath.Join(a.dataDir, "history")
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if entry.Type().IsRegular() && (ext == ".json" || ext == ".reset") {
			if err := removeLocal(filepath.Join(dir, entry.Name())); err != nil {
				return nil, err
			}
		}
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

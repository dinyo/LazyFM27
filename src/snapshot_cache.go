package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	fastjson "github.com/goccy/go-json"
)

// Bump when the normalized/enriched snapshot shape changes. The cache is only
// a derived copy of dump.json and can always be rebuilt from the raw snapshot.
const snapshotCacheVersion = 1

const (
	snapshotCacheFile         = "snapshot-cache.json"
	snapshotCacheManifestFile = "snapshot-cache.meta.json"
)

type snapshotCacheManifest struct {
	Key  string `json:"key"`
	Size int64  `json:"size"`
}

// snapshotCacheKey ties a cache entry to the raw dump, active preset and cache
// format. A changed preset or a new scan therefore misses instead of serving
// scores calculated with different weights.
func snapshotCacheKey(info os.FileInfo, data object, requestedPreset, hasEffectivePreset bool) (string, bool) {
	if info == nil || !info.Mode().IsRegular() {
		return "", false
	}
	presetKey := "none"
	if requestedPreset {
		raw, err := json.Marshal(data)
		if err != nil {
			return "", false
		}
		presetKey = fmt.Sprintf("preset:%x", sha256.Sum256(raw))
	} else if hasEffectivePreset {
		// SetDomainPreset compiled a preset whose original request is gone.
		// Do not risk serving a cache built for another preset.
		return "", false
	}
	stamp := fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size())
	digest := sha256.Sum256([]byte(fmt.Sprintf("v%d\n%s\n%s", snapshotCacheVersion, stamp, presetKey)))
	return fmt.Sprintf("%x", digest), true
}

func (a *App) snapshotCachePath(name string) string {
	return filepath.Join(a.dataDir, name)
}

func removeSnapshotCache(dataDir string) error {
	return errors.Join(
		removeLocal(filepath.Join(dataDir, snapshotCacheManifestFile)),
		removeLocal(filepath.Join(dataDir, snapshotCacheFile)),
	)
}

// snapshotCacheEntry validates the small cache manifest and the body file
// without reading the (potentially hundreds of MB) snapshot itself.
func (a *App) snapshotCacheEntry(key string) (string, int64, bool) {
	rawManifest, err := os.ReadFile(a.snapshotCachePath(snapshotCacheManifestFile))
	if err != nil {
		return "", 0, false
	}
	var manifest snapshotCacheManifest
	if json.Unmarshal(rawManifest, &manifest) != nil || manifest.Key != key || manifest.Size <= 0 {
		return "", 0, false
	}
	cachePath := a.snapshotCachePath(snapshotCacheFile)
	info, err := os.Stat(cachePath)
	if err != nil || !info.Mode().IsRegular() || info.Size() != manifest.Size {
		return "", 0, false
	}
	return cachePath, manifest.Size, true
}

// PrepareSnapshot reports the cache key and starts restoring the Go domain
// copy without sending the snapshot bytes to the renderer. The renderer can
// then hydrate instantly from its own structured cache.
func (a *App) PrepareSnapshot(data object) (object, error) {
	var requestedPreset *metaPreset
	var err error
	if len(data) > 0 {
		requestedPreset, err = compileMetaPreset(data)
		if err != nil {
			return nil, err
		}
	}
	a.mu.Lock()
	path := a.dataDir + string(os.PathSeparator) + "dump.json"
	revision := a.dumpRevision
	preset := a.domainPreset
	if requestedPreset != nil {
		preset = requestedPreset
		a.domainPreset = requestedPreset
	}
	a.mu.Unlock()

	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	key, cacheable := snapshotCacheKey(info, data, requestedPreset != nil, preset != nil)
	if !cacheable {
		return object{"key": "", "hit": false}, nil
	}
	cachePath, _, ok := a.snapshotCacheEntry(key)
	if !ok {
		return object{"key": key, "hit": false}, nil
	}

	a.mu.Lock()
	if a.dumpRevision != revision {
		a.mu.Unlock()
		return object{"key": key, "hit": false}, nil
	}
	if a.domainSnapshot != nil && a.domainKey == key {
		a.mu.Unlock()
		return object{"key": key, "hit": true}, nil
	}
	if a.domainSnapshot == nil && a.domainRestore != nil && a.domainRestoreKey == key {
		a.mu.Unlock()
		return object{"key": key, "hit": true}, nil
	}
	done := make(chan struct{})
	a.domainSnapshot = nil
	a.domainPlayers = nil
	a.domainHistory = nil
	a.domainKey = ""
	a.domainRestore = done
	a.domainRestoreKey = key
	a.mu.Unlock()

	go a.restoreSnapshotCacheFile(cachePath, key, revision, done)
	return object{"key": key, "hit": true}, nil
}

func (a *App) restoreSnapshotCacheFile(path, key string, revision uint64, done chan struct{}) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		a.mu.Lock()
		if a.domainRestore == done {
			a.domainRestore = nil
			a.domainRestoreKey = ""
		}
		a.mu.Unlock()
		close(done)
		return
	}
	a.restoreSnapshotCache(encoded, key, revision, done)
}

// cachedSnapshotBytes returns the precomputed response for the current dump
// and preset. Reading the cache skips decoding, enriching and re-encoding the
// raw snapshot; the Go domain copy is restored in the background.
func (a *App) cachedSnapshotBytes(key string, revision uint64) ([]byte, bool) {
	cachePath, size, ok := a.snapshotCacheEntry(key)
	if !ok {
		return nil, false
	}
	encoded, err := os.ReadFile(cachePath)
	if err != nil || int64(len(encoded)) != size {
		return nil, false
	}

	a.mu.Lock()
	if a.dumpRevision != revision {
		a.mu.Unlock()
		return nil, false
	}
	if a.domainSnapshot != nil && a.domainKey == key {
		a.mu.Unlock()
		return encoded, true
	}
	if a.domainSnapshot == nil && a.domainRestore != nil && a.domainRestoreKey == key {
		a.mu.Unlock()
		return encoded, true
	}
	done := make(chan struct{})
	a.domainSnapshot = nil
	a.domainPlayers = nil
	a.domainHistory = nil
	a.domainKey = ""
	a.domainRestore = done
	a.domainRestoreKey = key
	a.mu.Unlock()

	go a.restoreSnapshotCache(encoded, key, revision, done)
	return encoded, true
}

func (a *App) restoreSnapshotCache(encoded []byte, key string, revision uint64, done chan struct{}) {
	var dump object
	err := fastjson.Unmarshal(encoded, &dump)
	if err == nil && (dump["complete"] != true || !truthy(asObject(dump["meta"])["generated"])) {
		err = errors.New("the cached snapshot is incomplete")
	}
	a.mu.Lock()
	if err == nil && a.domainRestore == done && a.dumpRevision == revision {
		a.domainSnapshot = dump
		a.domainPlayers = nil
		a.domainHistory = nil
		a.domainKey = key
	}
	if a.domainRestore == done {
		a.domainRestore = nil
		a.domainRestoreKey = ""
	}
	a.mu.Unlock()
	close(done)
}

func (a *App) writeSnapshotCache(key string, encoded []byte) error {
	manifest, err := json.Marshal(snapshotCacheManifest{Key: key, Size: int64(len(encoded))})
	if err != nil {
		return err
	}
	// The cache body must exist before the manifest points to it.
	if err := writeLocal(a.snapshotCachePath(snapshotCacheFile), encoded); err != nil {
		return err
	}
	return writeLocal(a.snapshotCachePath(snapshotCacheManifestFile), manifest)
}

// waitDomainRestore waits only when a background cache restore is pending.
func (a *App) waitDomainRestore() {
	for {
		a.mu.Lock()
		if a.domainSnapshot != nil || a.domainRestore == nil {
			a.mu.Unlock()
			return
		}
		done := a.domainRestore
		a.mu.Unlock()
		<-done
	}
}

// waitDomainSnapshot waits for a pending cache restore and reports whether a
// snapshot is actually available.
func (a *App) waitDomainSnapshot() error {
	a.waitDomainRestore()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.domainSnapshot == nil {
		return errors.New("snapshot is not loaded")
	}
	return nil
}

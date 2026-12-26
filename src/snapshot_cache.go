package main

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// The snapshot database is the only persistent data store. There is no JSON
// transfer or JSON cache: the renderer queries rows from Go/SQLite directly.

func snapshotPresetFingerprint(data object) string {
	var b strings.Builder
	writeFingerprint(&b, data)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(b.String())))
}

func writeFingerprint(b *strings.Builder, value any) {
	switch v := value.(type) {
	case object:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for _, k := range keys {
			b.WriteString(strconv.Quote(k))
			b.WriteByte(':')
			writeFingerprint(b, v[k])
			b.WriteByte(',')
		}
		b.WriteByte('}')
	case map[string]float64:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for _, k := range keys {
			b.WriteString(strconv.Quote(k))
			b.WriteByte(':')
			writeFingerprint(b, v[k])
			b.WriteByte(',')
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for _, item := range v {
			writeFingerprint(b, item)
			b.WriteByte(',')
		}
		b.WriteByte(']')
	case string:
		b.WriteString(strconv.Quote(v))
	case bool:
		if v {
			b.WriteString("1")
		} else {
			b.WriteString("0")
		}
	case nil:
		b.WriteString("null")
	default:
		if n, ok := domainNumber(v); ok {
			b.WriteString(strconv.FormatFloat(n, 'g', -1, 64))
		} else {
			b.WriteString(strconv.Quote(fmt.Sprint(v)))
		}
	}
}

func readSnapshotPresetHash(path string) (string, error) {
	db, err := openSQLite(path)
	if err != nil {
		return "", err
	}
	defer db.Close()
	var hash string
	err = db.QueryRow(`SELECT text FROM snapshot_meta WHERE path='__preset_hash'`).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return hash, err
}

func readSnapshotMetaAndCounts(path string) (object, object, error) {
	db, err := openSQLite(path)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT path, kind, num, text FROM snapshot_meta`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	meta := object{}
	counts := object{"players": 0, "staff": 0, "clubs": 0}
	for rows.Next() {
		var path, kind string
		var num sql.NullFloat64
		var text sql.NullString
		if err := rows.Scan(&path, &kind, &num, &text); err != nil {
			return nil, nil, err
		}
		switch {
		case path == "__complete" || path == "__preset_hash":
			continue
		case strings.HasPrefix(path, "__count_"):
			if num.Valid {
				counts[strings.TrimPrefix(path, "__count_")] = num.Float64
			}
			continue
		}
		var value any
		switch kind {
		case "bool":
			value = num.Valid && num.Float64 != 0
		case "number":
			if num.Valid {
				value = num.Float64
			}
		case "array_number":
			if text.Valid {
				arr := []any{}
				if text.String != "" {
					for _, part := range strings.Split(text.String, pathSep) {
						if n, err := strconv.ParseFloat(part, 64); err == nil {
							arr = append(arr, n)
						}
					}
				}
				value = arr
			}
		default:
			if text.Valid {
				value = text.String
			}
		}
		unflattenSet(meta, path, value)
	}
	return meta, counts, rows.Err()
}

func (a *App) ensureSnapshotPreset(path string, requested *metaPreset, hash string) error {
	stored, err := readSnapshotPresetHash(path)
	if err != nil {
		return errors.New("the saved snapshot database is invalid")
	}
	if stored == hash {
		return nil
	}
	dump, err := readSnapshotSQLite(path)
	if err != nil {
		return err
	}
	adaptScoutDump(dump)
	enrichDomainClubs(dump)
	meta := asObject(dump["meta"])
	players := asRows(dump["players"])
	staffRows := asRows(dump["staff"])
	if requested != nil {
		ctx := newDomainEnrichmentContext(meta)
		ctx.cacheExpirations(players, staffRows)
		enrichDomainRows(players, func(player object) { enrichPlayerWithContext(player, requested, ctx) })
		enrichDomainRows(staffRows, func(staff object) { enrichStaffWithContext(staff, ctx) })
	}
	return writeSnapshotSQLite(path, dump, hash)
}

func (a *App) startDomainRestore(path, key string, revision uint64) {
	a.mu.Lock()
	if a.dumpRevision != revision {
		a.mu.Unlock()
		return
	}
	if a.domainSnapshot != nil && a.domainKey == key {
		a.mu.Unlock()
		return
	}
	if a.domainSnapshot == nil && a.domainRestore != nil && a.domainRestoreKey == key {
		a.mu.Unlock()
		return
	}
	done := make(chan struct{})
	a.domainSnapshot = nil
	a.domainPlayers = nil
	a.domainHistory = nil
	a.domainKey = ""
	a.domainRestore = done
	a.domainRestoreKey = key
	a.mu.Unlock()
	go a.restoreDomainSnapshot(path, key, revision, done)
}

func (a *App) restoreDomainSnapshot(path, key string, revision uint64, done chan struct{}) {
	dump, err := readSnapshotSQLite(path)
	if err == nil {
		for _, player := range asRows(dump["players"]) {
			if domain := asObject(player["_domain"]); domain != nil {
				domain["growth"] = nil
				domain["valueBefore"] = nil
			}
		}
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

// PrepareSnapshot opens the tabular snapshot database and starts loading the Go
// working copy in the background. It returns only small metadata to the UI.
func (a *App) PrepareSnapshot(data object) (object, error) {
	var requested *metaPreset
	var err error
	if len(data) > 0 {
		requested, err = compileMetaPreset(data)
		if err != nil {
			return nil, err
		}
	}
	hash := ""
	if len(data) > 0 {
		hash = snapshotPresetFingerprint(data)
	}
	a.mu.Lock()
	path := a.snapshotPath()
	revision := a.dumpRevision
	if requested != nil {
		a.domainPreset = requested
		a.domainPresetHash = hash
	}
	a.mu.Unlock()
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	if err := a.ensureSnapshotPreset(path, requested, hash); err != nil {
		return nil, err
	}
	meta, counts, err := readSnapshotMetaAndCounts(path)
	if err != nil {
		return nil, err
	}
	// Older snapshots built before real club catalogs populated IDs need one
	// automatic repair so features like Get Interest can resolve myClubId.
	if asFloat(meta["myClubId"]) <= 0 && stringValue(meta["myClub"]) != "" {
		if dump, repairErr := readSnapshotSQLite(path); repairErr == nil {
			adaptScoutDump(dump)
			if writeErr := writeSnapshotSQLite(path, dump, hash); writeErr == nil {
				meta, counts, err = readSnapshotMetaAndCounts(path)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size())
	a.startDomainRestore(path, key, revision)
	return object{
		"key": key, "hit": true, "meta": meta, "counts": counts,
	}, nil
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

// waitDomainSnapshot waits for a pending restore and reports whether a snapshot
// is actually available.
func (a *App) waitDomainSnapshot() error {
	a.waitDomainRestore()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.domainSnapshot == nil {
		return errors.New("snapshot is not loaded")
	}
	return nil
}

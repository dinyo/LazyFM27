package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

const pathSep = "\x1f"
const snapshotDBFile = "snapshot.sqlite"
const appDBFile = "app.sqlite"

type flatCell struct {
	kind  string
	value any
}

type sqlColumn struct {
	name string
	path string
	kind string
	ord  int
}

var appDBState struct {
	mu      sync.Mutex
	db      map[string]*sql.DB
	current string
}

func appStateDB() (*sql.DB, error) {
	appDBState.mu.Lock()
	defer appDBState.mu.Unlock()
	if appDBState.current == "" || appDBState.db[appDBState.current] == nil {
		return nil, errors.New("application state database is not open")
	}
	return appDBState.db[appDBState.current], nil
}

func openSQLite(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func closeAppDBs() {
	appDBState.mu.Lock()
	defer appDBState.mu.Unlock()
	for _, db := range appDBState.db {
		_ = db.Close()
	}
	appDBState.db = nil
	appDBState.current = ""
}

func (a *App) stateDB() (*sql.DB, error) {
	appDBState.mu.Lock()
	defer appDBState.mu.Unlock()
	if appDBState.db == nil {
		appDBState.db = map[string]*sql.DB{}
	}
	path := filepath.Join(a.dataDir, appDBFile)
	if db := appDBState.db[path]; db != nil {
		return db, nil
	}
	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS shortlist(player_id INTEGER PRIMARY KEY);
		CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value TEXT);
		CREATE TABLE IF NOT EXISTS history_reset(save_key TEXT PRIMARY KEY, day TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS history_dates(save_key TEXT NOT NULL, day TEXT NOT NULL, ord INTEGER NOT NULL, PRIMARY KEY(save_key, day));
		CREATE TABLE IF NOT EXISTS history_points(save_key TEXT NOT NULL, player_id INTEGER NOT NULL, day TEXT NOT NULL, ca REAL, pa REAL, value REAL, PRIMARY KEY(save_key, player_id, day));
	`)
	if err != nil {
		db.Close()
		return nil, err
	}
	appDBState.db[path] = db
	appDBState.current = path
	return db, nil
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + pathSep + key
}

func numberText(v any) string {
	switch n := v.(type) {
	case float64:
		return strconv.FormatFloat(n, 'g', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(n), 'g', -1, 32)
	case int:
		return strconv.Itoa(n)
	case int64:
		return strconv.FormatInt(n, 10)
	case int32:
		return strconv.FormatInt(int64(n), 10)
	case uint32:
		return strconv.FormatUint(uint64(n), 10)
	default:
		return ""
	}
}

// flattenValue turns nested objects into dotted/separator paths and scalar
// arrays into delimiter-joined strings. No JSON is stored anywhere.
var transientDomainKeys = map[string]bool{
	"detailsReady": true, "projectedAttrs": true, "roleScores": true, "bestRoles": true,
	"metaRawByPosition": true, "metaPositionRows": true, "metaPaPositionRows": true,
	"attributeContributions": true, "projectedAttributeContributions": true, "synergyByGroup": true,
}

func flattenValue(prefix string, value any, out map[string]flatCell) {
	switch v := value.(type) {
	case object:
		for k, child := range v {
			if prefix == "_domain" && transientDomainKeys[k] {
				continue
			}
			flattenValue(joinPath(prefix, k), child, out)
		}
	case map[string]float64:
		for k, child := range v {
			flattenValue(joinPath(prefix, k), child, out)
		}
	case map[string]string:
		for k, child := range v {
			flattenValue(joinPath(prefix, k), child, out)
		}
	case []any:
		if prefix == "" {
			return
		}
		kind := "array_text"
		parts := make([]string, 0, len(v))
		for _, item := range v {
			switch e := item.(type) {
			case nil:
				parts = append(parts, "")
			case string:
				parts = append(parts, e)
			case bool:
				kind = "array_number"
				if e {
					parts = append(parts, "1")
				} else {
					parts = append(parts, "0")
				}
			default:
				if text := numberText(e); text != "" {
					kind = "array_number"
					parts = append(parts, text)
				} else {
					kind = "array_text"
					parts = append(parts, fmt.Sprint(e))
				}
			}
		}
		out[prefix] = flatCell{kind: kind, value: strings.Join(parts, pathSep)}
	case []string:
		parts := v
		out[prefix] = flatCell{kind: "array_text", value: strings.Join(parts, pathSep)}
	case []float64:
		parts := make([]string, len(v))
		for i, n := range v {
			parts[i] = strconv.FormatFloat(n, 'g', -1, 64)
		}
		out[prefix] = flatCell{kind: "array_number", value: strings.Join(parts, pathSep)}
	case []int:
		parts := make([]string, len(v))
		for i, n := range v {
			parts[i] = strconv.Itoa(n)
		}
		out[prefix] = flatCell{kind: "array_number", value: strings.Join(parts, pathSep)}
	case string:
		out[prefix] = flatCell{kind: "text", value: v}
	case bool:
		out[prefix] = flatCell{kind: "bool", value: v}
	case nil:
		out[prefix] = flatCell{}
	default:
		if text := numberText(v); text != "" {
			out[prefix] = flatCell{kind: "number", value: v}
		} else if prefix != "" {
			out[prefix] = flatCell{kind: "text", value: fmt.Sprint(v)}
		}
	}
}

func flattenRecord(record object) map[string]flatCell {
	out := make(map[string]flatCell)
	flattenValue("", record, out)
	return out
}

func sqlTypeForKind(kind string) string {
	switch kind {
	case "number":
		return "REAL"
	case "bool":
		return "INTEGER"
	default:
		return "TEXT"
	}
}

func sqlArg(cell flatCell) any {
	if cell.kind == "" && cell.value == nil {
		return nil
	}
	switch v := cell.value.(type) {
	case bool:
		if v {
			return int64(1)
		}
		return int64(0)
	case float64, float32, int, int64, int32, uint32, string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

func collectColumns(rows []object) ([]sqlColumn, map[string]int) {
	byPath := map[string]*sqlColumn{}
	order := []*sqlColumn{}
	for _, row := range rows {
		flat := flattenRecord(row)
		for path, cell := range flat {
			col := byPath[path]
			if col == nil {
				col = &sqlColumn{path: path, kind: cell.kind, ord: len(order)}
				byPath[path] = col
				order = append(order, col)
			} else if col.kind == "" && cell.kind != "" {
				col.kind = cell.kind
			}
		}
	}
	columns := make([]sqlColumn, len(order))
	index := make(map[string]int, len(order))
	for i, col := range order {
		if col.kind == "" {
			col.kind = "text"
		}
		col.name = fmt.Sprintf("c%d", i)
		columns[i] = *col
		index[col.path] = i
	}
	return columns, index
}

func quoted(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func createRecordTable(tx *sql.Tx, table string, rows []object, columns []sqlColumn) error {
	defs := make([]string, 0, len(columns)+1)
	defs = append(defs, `rid INTEGER PRIMARY KEY`)
	for _, col := range columns {
		defs = append(defs, quoted(col.name)+" "+sqlTypeForKind(col.kind))
		if _, err := tx.Exec(`INSERT INTO record_columns(table_name, ord, col_name, path, kind) VALUES(?,?,?,?,?)`, table, col.ord, col.name, col.path, col.kind); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`CREATE TABLE ` + quoted(table) + `(` + strings.Join(defs, ",") + `)`); err != nil {
		return err
	}
	if len(columns) == 0 {
		return nil
	}
	names := make([]string, len(columns)+1)
	names[0] = "rid"
	marks := make([]string, len(columns)+1)
	marks[0] = "?"
	for i, col := range columns {
		names[i+1] = quoted(col.name)
		marks[i+1] = "?"
	}
	stmt, err := tx.Prepare(`INSERT INTO ` + quoted(table) + `(` + strings.Join(names, ",") + `) VALUES (` + strings.Join(marks, ",") + `)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	args := make([]any, len(columns)+1)
	for rid, row := range rows {
		flat := flattenRecord(row)
		args[0] = rid
		for i, col := range columns {
			if cell, ok := flat[col.path]; ok {
				args[i+1] = sqlArg(cell)
			} else {
				args[i+1] = nil
			}
		}
		if _, err := stmt.Exec(args...); err != nil {
			return err
		}
	}
	return nil
}

// writeSnapshotSQLite atomically stores the adapted/enriched snapshot as
// relational tables. Every player/staff/club field becomes a typed column.
func writeSnapshotSQLite(path string, dump object, presetHash string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".snapshot-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	if err := os.Remove(tmpPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	db, err := openSQLite(tmpPath)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		db.Close()
		if !ok {
			_ = os.Remove(tmpPath)
			_ = os.Remove(tmpPath + "-journal")
			_ = os.Remove(tmpPath + "-wal")
			_ = os.Remove(tmpPath + "-shm")
		}
	}()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`CREATE TABLE snapshot_meta(path TEXT PRIMARY KEY, kind TEXT NOT NULL, num REAL, text TEXT)`); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`CREATE TABLE record_columns(table_name TEXT NOT NULL, ord INTEGER NOT NULL, col_name TEXT NOT NULL, path TEXT NOT NULL, kind TEXT NOT NULL, PRIMARY KEY(table_name, col_name))`); err != nil {
		tx.Rollback()
		return err
	}
	insertMeta, err := tx.Prepare(`INSERT INTO snapshot_meta(path,kind,num,text) VALUES(?,?,?,?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	meta := asObject(dump["meta"])
	if meta == nil {
		meta = object{}
	}
	flatMeta := flattenRecord(meta)
	for path, cell := range flatMeta {
		var num any
		var text any
		if cell.kind == "number" || cell.kind == "bool" || cell.kind == "array_number" {
			if cell.kind == "bool" {
				if cell.value == true {
					num = float64(1)
				} else {
					num = float64(0)
				}
			} else if cell.kind == "array_number" {
				text = sqlArg(cell)
			} else {
				num = sqlArg(cell)
			}
		} else {
			text = sqlArg(cell)
		}
		if _, err := insertMeta.Exec(path, cell.kind, num, text); err != nil {
			insertMeta.Close()
			tx.Rollback()
			return err
		}
	}
	if _, err := insertMeta.Exec("__complete", "bool", 1.0, nil); err != nil {
		insertMeta.Close()
		tx.Rollback()
		return err
	}
	if _, err := insertMeta.Exec("__preset_hash", "text", nil, presetHash); err != nil {
		insertMeta.Close()
		tx.Rollback()
		return err
	}
	for _, name := range []string{"players", "staff", "clubs"} {
		rows := asRows(dump[name])
		if _, err := insertMeta.Exec("__count_"+name, "number", float64(len(rows)), nil); err != nil {
			insertMeta.Close()
			tx.Rollback()
			return err
		}
		columns, _ := collectColumns(rows)
		if err := createRecordTable(tx, name, rows, columns); err != nil {
			insertMeta.Close()
			tx.Rollback()
			return err
		}
	}
	insertMeta.Close()
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := db.Close(); err != nil {
		return err
	}
	if err := replaceFile(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}

func scanSnapshotMeta(db *sql.DB) (object, bool, error) {
	rows, err := db.Query(`SELECT path, kind, num, text FROM snapshot_meta`)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	meta := object{}
	complete := false
	for rows.Next() {
		var path, kind string
		var num sql.NullFloat64
		var text sql.NullString
		if err := rows.Scan(&path, &kind, &num, &text); err != nil {
			return nil, false, err
		}
		if path == "__complete" {
			complete = num.Valid && num.Float64 != 0
			continue
		}
		if strings.HasPrefix(path, "__count_") || path == "__preset_hash" {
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
	return meta, complete, rows.Err()
}

func unflattenSet(root object, path string, value any) {
	parts := strings.Split(path, pathSep)
	target := root
	for _, part := range parts[:len(parts)-1] {
		child, ok := target[part].(object)
		if !ok {
			child = object{}
			target[part] = child
		}
		target = child
	}
	target[parts[len(parts)-1]] = value
}

func decodeCell(kind string, raw any) any {
	if raw == nil {
		return nil
	}
	switch kind {
	case "bool":
		switch v := raw.(type) {
		case int64:
			return v != 0
		case bool:
			return v
		case float64:
			return v != 0
		}
	case "number":
		switch v := raw.(type) {
		case float64:
			return v
		case int64:
			return float64(v)
		case []byte:
			if n, err := strconv.ParseFloat(string(v), 64); err == nil {
				return n
			}
		case string:
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				return n
			}
		}
	case "array_text":
		text := stringValue(raw)
		if b, ok := raw.([]byte); ok {
			text = string(b)
		}
		if text == "" {
			return []any{}
		}
		parts := strings.Split(text, pathSep)
		out := make([]any, len(parts))
		for i, part := range parts {
			out[i] = part
		}
		return out
	case "array_number":
		text := stringValue(raw)
		if b, ok := raw.([]byte); ok {
			text = string(b)
		}
		out := []any{}
		if text != "" {
			for _, part := range strings.Split(text, pathSep) {
				if n, err := strconv.ParseFloat(part, 64); err == nil {
					out = append(out, n)
				}
			}
		}
		return out
	default:
		if b, ok := raw.([]byte); ok {
			return string(b)
		}
		if s, ok := raw.(string); ok {
			return s
		}
		if raw != nil {
			return fmt.Sprint(raw)
		}
	}
	return nil
}

func readRecordTable(db *sql.DB, table string) ([]object, error) {
	cols, err := db.Query(`SELECT ord, col_name, path, kind FROM record_columns WHERE table_name=? ORDER BY ord`, table)
	if err != nil {
		return nil, err
	}
	var columns []sqlColumn
	for cols.Next() {
		var col sqlColumn
		if err := cols.Scan(&col.ord, &col.name, &col.path, &col.kind); err != nil {
			cols.Close()
			return nil, err
		}
		columns = append(columns, col)
	}
	if err := cols.Close(); err != nil {
		return nil, err
	}
	selectCols := []string{"rid"}
	for _, col := range columns {
		selectCols = append(selectCols, quoted(col.name))
	}
	rows, err := db.Query(`SELECT ` + strings.Join(selectCols, ",") + ` FROM ` + quoted(table) + ` ORDER BY rid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []object{}
	raw := make([]any, len(selectCols))
	ptrs := make([]any, len(selectCols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	for rows.Next() {
		for i := range raw {
			raw[i] = nil
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		record := object{}
		for i, col := range columns {
			unflattenSet(record, col.path, decodeCell(col.kind, raw[i+1]))
		}
		out = append(out, record)
	}
	return out, rows.Err()
}

func readSnapshotSQLite(path string) (object, error) {
	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	meta, complete, err := scanSnapshotMeta(db)
	if err != nil {
		return nil, errors.New("the saved snapshot database is invalid")
	}
	if !complete || !truthy(meta["generated"]) {
		return nil, errors.New("the snapshot is incomplete. Try again in a moment.")
	}
	dump := object{"complete": true, "meta": meta}
	for _, table := range []string{"players", "staff", "clubs"} {
		rows, err := readRecordTable(db, table)
		if err != nil {
			return nil, err
		}
		list := make([]any, len(rows))
		for i := range rows {
			list[i] = rows[i]
		}
		dump[table] = list
	}
	return dump, nil
}

func (a *App) snapshotPath() string {
	return filepath.Join(a.dataDir, snapshotDBFile)
}

// readSnapshotClubs reads only the club catalog from SQLite. The full restore
// (readSnapshotSQLite) also materializes every player/staff row, which is
// needlessly slow for the Clubs tab: clubs are ~4k rows x 30 columns versus
// ~47k players x 172 columns, so this path returns in milliseconds and never
// blocks on the background full-snapshot restore.
func readSnapshotClubs(path string) ([]object, error) {
	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	meta, complete, err := scanSnapshotMeta(db)
	if err != nil {
		return nil, errors.New("the saved snapshot database is invalid")
	}
	if !complete || !truthy(meta["generated"]) {
		return nil, errors.New("the snapshot is incomplete. Try again in a moment.")
	}
	return readRecordTable(db, "clubs")
}

// clubRows returns the club catalog for the Clubs view, preferring SQLite so
// it is available immediately after PrepareSnapshot. The in-memory snapshot is
// only a fallback (tests, freshly published scans whose file write lagged).
// Rows are cached against the snapshot file identity so repeat tab visits and
// sorts do not re-read SQLite; bumpQueryEpoch clears it on any data change.
func (a *App) clubRows() ([]object, error) {
	a.mu.RLock()
	snapshot := a.domainSnapshot
	key := a.domainKey
	a.mu.RUnlock()
	if snapshot != nil {
		if rows := asRows(snapshot["clubs"]); len(rows) > 0 {
			return rows, nil
		}
	}
	path := a.snapshotPath()
	if info, err := os.Stat(path); err == nil {
		fileKey := fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size())
		a.clubRowsMu.Lock()
		if a.clubRowsCache != nil && a.clubRowsKey == fileKey {
			cached := a.clubRowsCache
			a.clubRowsMu.Unlock()
			return cached, nil
		}
		a.clubRowsMu.Unlock()
		rows, err := readSnapshotClubs(path)
		if err != nil {
			return nil, err
		}
		a.clubRowsMu.Lock()
		a.clubRowsKey = fileKey
		a.clubRowsCache = rows
		a.clubRowsMu.Unlock()
		return rows, nil
	}
	if key != "" || snapshot != nil {
		return asRows(snapshot["clubs"]), nil
	}
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	return asRows(a.domainSnapshot["clubs"]), nil
}

// clubActiveDivisions counts players per division straight from SQLite (one
// cheap GROUP BY) instead of materializing every player row. Returns an error
// when the file is unavailable so the caller can fall back to memory.
func (a *App) clubActiveDivisions() (map[string]int, error) {
	path := a.snapshotPath()
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	db, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT COALESCE(div,'') AS d, COUNT(*) AS c FROM players GROUP BY d`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var division string
		var count int
		if err := rows.Scan(&division, &count); err != nil {
			return nil, err
		}
		if division = strings.TrimSpace(division); division != "" {
			counts[division] += count
		}
	}
	return counts, rows.Err()
}

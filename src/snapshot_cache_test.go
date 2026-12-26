package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const testSnapshotDump = `{"complete":true,"meta":{"generated":"2026-12-24T10:00:00","manager":"Sam","myClub":"Town","gameDate":"2027-02-01"},"players":[{"id":1,"name":"Alex","club":"Town","ca":100,"pa":120,"attrs":{"Finishing":14},"posProficiency":{"ST":16}}],"staff":[{"id":2,"name":"Coach"}],"clubs":[{"id":3,"name":"Town"}]}`

func testSnapshotPreset(weight float64) object {
	return object{
		"baseline":         8.0,
		"group_scale":      object{"ST": 1.0},
		"position_weights": object{"ST": object{"Finishing": weight}},
	}
}

func TestSnapshotCacheSkipsRawParsingOnReopen(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dump.json")
	if err := os.WriteFile(path, []byte(testSnapshotDump), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	preset := testSnapshotPreset(12)

	first := &App{dataDir: dir}
	encoded, err := first.loadSnapshot(preset)
	if err != nil || len(encoded) == 0 {
		t.Fatalf("first load = %v, %v", len(encoded), err)
	}
	for _, name := range []string{snapshotCacheFile, snapshotCacheManifestFile} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("cache file %s missing: %v", name, err)
		}
	}

	// Same size and mtime must hit the cache without reading the raw dump.
	if err := os.WriteFile(path, bytes.Repeat([]byte(" "), len(testSnapshotDump)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	reopened := &App{dataDir: dir}
	if _, err := reopened.loadSnapshot(preset); err != nil {
		t.Fatalf("cached load parsed the raw dump: %v", err)
	}
	if err := reopened.waitDomainSnapshot(); err != nil {
		t.Fatalf("background restore failed: %v", err)
	}
	values, err := reopened.DomainRankValues(object{"metric": "ca", "population": "players"})
	if err != nil || len(values) != 1 || values[0] != 100 {
		t.Fatalf("restored snapshot ranks = %v, %v", values, err)
	}
}

func TestPrepareSnapshotRestoresWithoutReadingRawDump(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dump.json")
	if err := os.WriteFile(path, []byte(testSnapshotDump), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	preset := testSnapshotPreset(12)
	if _, err := (&App{dataDir: dir}).loadSnapshot(preset); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte(" "), len(testSnapshotDump)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}

	app := &App{dataDir: dir}
	prepared, err := app.PrepareSnapshot(preset)
	if err != nil || prepared["hit"] != true || prepared["key"] == "" {
		t.Fatalf("prepare = %#v, %v", prepared, err)
	}
	if err := app.waitDomainSnapshot(); err != nil {
		t.Fatalf("prepared restore failed: %v", err)
	}
	values, err := app.DomainRankValues(object{"metric": "ca", "population": "players"})
	if err != nil || len(values) != 1 || values[0] != 100 {
		t.Fatalf("restored snapshot ranks = %v, %v", values, err)
	}
}

func TestSnapshotCacheInvalidatesOnDumpOrPresetChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dump.json")
	if err := os.WriteFile(path, []byte(testSnapshotDump), 0600); err != nil {
		t.Fatal(err)
	}
	app := &App{dataDir: dir}
	if _, err := app.loadSnapshot(testSnapshotPreset(12)); err != nil {
		t.Fatal(err)
	}
	firstManifest, err := os.ReadFile(filepath.Join(dir, snapshotCacheManifestFile))
	if err != nil {
		t.Fatal(err)
	}

	// A different preset uses the same dump but must not reuse its scores.
	if _, err := app.loadSnapshot(testSnapshotPreset(13)); err != nil {
		t.Fatal(err)
	}
	secondManifest, err := os.ReadFile(filepath.Join(dir, snapshotCacheManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(firstManifest, secondManifest) {
		t.Fatal("preset change reused the old snapshot cache")
	}

	// A new dump must replace the cached copy.
	changed := testSnapshotDump + " "
	if err := os.WriteFile(path, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	next := &App{dataDir: dir}
	if _, err := next.loadSnapshot(testSnapshotPreset(13)); err != nil {
		t.Fatal(err)
	}
	if err := next.waitDomainSnapshot(); err != nil {
		t.Fatal(err)
	}
	thirdManifest, err := os.ReadFile(filepath.Join(dir, snapshotCacheManifestFile))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(secondManifest, thirdManifest) {
		t.Fatal("new dump reused the old snapshot cache")
	}
}

func TestSnapshotCacheClearedWithData(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dump.json"), []byte(testSnapshotDump), 0600); err != nil {
		t.Fatal(err)
	}
	app := &App{dataDir: dir}
	if _, err := app.loadSnapshot(testSnapshotPreset(12)); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ClearData(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{snapshotCacheFile, snapshotCacheManifestFile, "dump.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after ClearData: %v", name, err)
		}
	}
}

func TestSnapshotCacheRealDump(t *testing.T) {
	source := os.Getenv("SNAPSHOT_FILE")
	if source == "" {
		t.Skip("set SNAPSHOT_FILE to a local dump.json")
	}
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dump.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	preset := testSnapshotPreset(12)

	start := time.Now()
	first := &App{dataDir: dir}
	if _, err := first.loadSnapshot(preset); err != nil {
		t.Fatal(err)
	}
	t.Logf("cold load: %s", time.Since(start))

	start = time.Now()
	second := &App{dataDir: dir}
	if _, err := second.loadSnapshot(preset); err != nil {
		t.Fatal(err)
	}
	t.Logf("cached response: %s", time.Since(start))

	start = time.Now()
	if err := second.waitDomainSnapshot(); err != nil {
		t.Fatal(err)
	}
	t.Logf("background restore: %s", time.Since(start))
	values, err := second.DomainRankValues(object{"metric": "ca", "population": "players"})
	if err != nil || len(values) == 0 {
		t.Fatalf("restored ranks = %d values, %v", len(values), err)
	}
}

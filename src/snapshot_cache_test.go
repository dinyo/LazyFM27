package main

import (
	"os"
	"path/filepath"
	"testing"
)

func testSnapshotDumpObject() object {
	return object{
		"complete": true,
		"meta": object{
			"generated": "2026-12-24T10:00:00", "manager": "Sam", "myClub": "Town",
			"myClubId": 10.0, "gameDate": "2027-02-01", "gameYear": 2027.0,
		},
		"players": []any{
			object{
				"id": 1.0, "name": "Alex", "club": "Town", "clubId": 10.0, "div": "League", "nat": []any{"England"},
				"ca": 100.0, "pa": 120.0, "age": 24.0, "value": 1000000.0, "wage": 1000.0,
				"attrs": object{"Finishing": 14.0, "Pace": 15.0}, "posProficiency": object{"ST": 16.0},
			},
		},
		"staff": []any{object{"id": 2.0, "name": "Coach", "club": "Town", "ca": 90.0, "pa": 100.0}},
		"clubs": []any{object{"id": 10.0, "name": "Town", "nation": "England", "div": "League"}},
	}
}

func mustPreset(t *testing.T, data object) *metaPreset {
	t.Helper()
	preset, err := compileMetaPreset(data)
	if err != nil {
		t.Fatal(err)
	}
	return preset
}

func testSnapshotPreset(weight float64) object {
	return object{
		"baseline":         8.0,
		"group_scale":      object{"ST": 1.0},
		"position_weights": object{"ST": object{"Finishing": weight}},
	}
}

func publishTestSnapshot(t *testing.T, app *App) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(app.dataDir, "scout"), 0700); err != nil {
		t.Fatal(err)
	}
	data, err := encodeSnapshotBinary(testSnapshotDumpObject())
	if err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(app.dataDir, "scout", "scan.bin")
	if err := os.WriteFile(stage, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.publishScan(stage); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareSnapshotRestoresTabularDatabase(t *testing.T) {
	dir := t.TempDir()
	app := &App{dataDir: dir}
	presetData := testSnapshotPreset(12)
	if _, err := app.SetDomainPreset(presetData); err != nil {
		t.Fatal(err)
	}
	app.domainPreset = mustPreset(t, presetData)
	app.domainPresetHash = snapshotPresetFingerprint(presetData)
	publishTestSnapshot(t, app)
	if _, err := os.Stat(filepath.Join(dir, snapshotDBFile)); err != nil {
		t.Fatal(err)
	}

	reopened := &App{dataDir: dir}
	prepared, err := reopened.PrepareSnapshot(presetData)
	if err != nil || prepared["hit"] != true || prepared["key"] == "" {
		t.Fatalf("prepare = %#v, %v", prepared, err)
	}
	meta := asObject(prepared["meta"])
	if stringValue(meta["manager"]) != "Sam" {
		t.Fatalf("meta = %#v", meta)
	}
	if err := reopened.waitDomainSnapshot(); err != nil {
		t.Fatal(err)
	}
	rows, err := reopened.QueryRows(object{
		"mode": "players", "sortKey": "ca", "sortDir": -1.0,
		"filters": object{}, "offset": 0.0, "limit": 50.0,
	})
	if err != nil || rows["total"] != 1 {
		t.Fatalf("query rows = %#v, %v", rows, err)
	}
	row := asObject(asSlice(rows["rows"])[0])
	if stringValue(row["name"]) != "Alex" || asFloat(row["ca"]) != 100 {
		t.Fatalf("row = %#v", row)
	}
	if domain := asObject(row["_domain"]); domain == nil || asObject(domain["metaByPosition"])["ST"] == nil {
		t.Fatalf("domain was not persisted/restored: %#v", row["_domain"])
	}
}

func TestQueryRowsUsesSQLiteFastPathBeforeDomainRestore(t *testing.T) {
	dir := t.TempDir()
	app := &App{dataDir: dir}
	presetData := testSnapshotPreset(12)
	app.domainPreset = mustPreset(t, presetData)
	app.domainPresetHash = snapshotPresetFingerprint(presetData)
	publishTestSnapshot(t, app)

	fresh := &App{dataDir: dir}
	result, err := fresh.QueryRows(object{
		"mode": "players", "sortKey": "ca", "sortDir": -1.0,
		"filters":          object{"recruitableOnly": true},
		"genderPreference": "both",
		"offset":           0.0, "limit": 256.0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result["total"] != 1 {
		t.Fatalf("total = %v", result["total"])
	}
	row := asObject(asSlice(result["rows"])[0])
	if stringValue(row["name"]) != "Alex" || asFloat(row["ca"]) != 100 {
		t.Fatalf("row = %#v", row)
	}
	if asObject(row["attrs"])["Finishing"] == nil {
		t.Fatalf("attrs not reconstructed from columns: %#v", row["attrs"])
	}
	if asObject(row["_domain"])["metaByPosition"] == nil {
		t.Fatalf("_domain not reconstructed from columns: %#v", row["_domain"])
	}
}

func TestAdaptRealClubCatalogPopulatesMyClubID(t *testing.T) {
	dump := object{
		"meta": object{"myClub": "Town FC"},
		"players": []any{
			object{"id": 1.0, "name": "Alex", "club": "Town FC", "posProficiency": object{"ST": 15.0}},
		},
		"staff": []any{},
		"clubs": []any{
			object{"id": 77.0, "name": "Town FC", "nation": "England", "div": "League"},
		},
	}
	adaptScoutDump(dump)
	meta := asObject(dump["meta"])
	if asFloat(meta["myClubId"]) != 77 {
		t.Fatalf("myClubId = %v", meta["myClubId"])
	}
	player := asRows(dump["players"])[0]
	if asFloat(player["clubId"]) != 77 {
		t.Fatalf("player clubId = %v", player["clubId"])
	}
	if got := interestClub(dump, "Town FC"); got != 77 {
		t.Fatalf("interestClub = %d", got)
	}
}

func TestSyncSnapshotHistoryReturnsOnlyDates(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(closeAppDBs)
	app := &App{dataDir: dir}
	app.domainSnapshot = testSnapshotDumpObject()
	app.domainPreset = mustPreset(t, testSnapshotPreset(12))
	if err := app.HistoryAdd("", "Sam", "2027-01-01", []historyPlayer{{ID: 1, CA: 90}}); err != nil {
		t.Fatal(err)
	}
	if err := app.HistoryAdd("", "Sam", "2027-02-01", []historyPlayer{{ID: 1, CA: 100}}); err != nil {
		t.Fatal(err)
	}
	result, err := app.SyncSnapshotHistory(object{
		"saveName": "", "manager": "Sam", "period": "last", "gameDate": "2027-02-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	if dates := result["dates"].([]string); len(dates) != 2 {
		t.Fatalf("dates = %v", dates)
	}
	if _, ok := result["p"]; ok {
		t.Fatal("history patch map must not be sent to the renderer")
	}
	player := asRows(app.domainSnapshot["players"])[0]
	if asFloat(asObject(player["_domain"])["growth"]) != 10 {
		t.Fatalf("growth = %v", asObject(player["_domain"])["growth"])
	}
}

func TestSnapshotArchiveUseAndDelete(t *testing.T) {
	dir := t.TempDir()
	app := &App{dataDir: dir}
	first := testSnapshotDumpObject()
	second := testSnapshotDumpObject()
	asRows(second["staff"])[0]["name"] = "Second Coach"
	asRows(second["players"])[0]["name"] = "Second Player"
	asRows(second["players"])[0]["id"] = 7.0

	for _, dump := range []object{first, second} {
		data, err := encodeSnapshotBinary(dump)
		if err != nil {
			t.Fatal(err)
		}
		stage := filepath.Join(dir, "scout", "scan.bin")
		if err := os.MkdirAll(filepath.Dir(stage), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(stage, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := app.publishScan(stage); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := app.ListDumps()
	if err != nil || len(rows) != 1 || rows[0]["name"] != snapshotDBFile {
		t.Fatal(rows, err)
	}
	// Archive current active, then switch away and back using a second snapshot.
	stage := filepath.Join(dir, "scout", "scan.bin")
	if err := os.WriteFile(stage, mustBinary(t, first), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.publishScan(stage); err != nil {
		t.Fatal(err)
	}
	if err := app.archiveDump(); err != nil {
		t.Fatal(err)
	}
	rows, _ = app.ListDumps()
	if len(rows) != 2 {
		t.Fatalf("archive not created: %#v", rows)
	}
	var archive object
	for _, row := range rows {
		if row["name"] != snapshotDBFile {
			archive = row
		}
	}
	if err := os.WriteFile(stage, mustBinary(t, second), 0600); err != nil {
		t.Fatal(err)
	}
	if err := app.publishScan(stage); err != nil {
		t.Fatal(err)
	}
	if err := app.UseDump(archive["name"].(string), archive["stamp"].(string)); err != nil {
		t.Fatal(err)
	}
	active, err := dumpInfo(filepath.Join(dir, snapshotDBFile))
	if err != nil || active["manager"] != "Sam" || active["club"] != "Town" {
		t.Fatal(active, err)
	}
	if err := app.DeleteDump(snapshotDBFile, "stale"); err == nil {
		t.Fatal("stale delete accepted")
	}
	if err := app.DeleteDump(snapshotDBFile, active["stamp"].(string)); err != nil {
		t.Fatal(err)
	}
}

func mustBinary(t *testing.T, dump object) []byte {
	t.Helper()
	data, err := encodeSnapshotBinary(dump)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestClearDataRemovesSnapshotsAndState(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(closeAppDBs)
	app := &App{dataDir: dir}
	app.domainPreset = mustPreset(t, testSnapshotPreset(12))
	publishTestSnapshot(t, app)
	if err := app.HistoryAdd("", "Sam", "2027-01-01", []historyPlayer{{ID: 1, CA: 100}}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.ClearData(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{snapshotDBFile, "scout/scan.bin"} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name))); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after ClearData: %v", name, err)
		}
	}
	dates := app.HistorySeries(1, "", "Sam")["dates"].([]string)
	if len(dates) != 0 {
		t.Fatalf("history survived ClearData: %v", dates)
	}
}

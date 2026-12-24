package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanPublication(t *testing.T) {
	a := App{dataDir: t.TempDir()}
	path := filepath.Join(a.dataDir, "candidate.json")
	const good = `{"meta":{"generated":"test"},"players":[{}],"staff":[{}],"clubs":[{}],"complete":true}`
	for i, data := range []string{good, `{"meta":{"generated":"test"},"players":[{}],"complete":true}`, good[:len(good)-1]} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		err := a.publishScan(path)
		if (err == nil) != (i == 0) || a.dumpRevision != 1 {
			t.Fatalf("case %d: %v revision %d", i, err, a.dumpRevision)
		}
		got, err := os.ReadFile(filepath.Join(a.dataDir, "dump.json"))
		if err != nil || string(got) != good {
			t.Fatal("unexpected published snapshot", err)
		}
	}
}

func TestStatusIncludesScanProgress(t *testing.T) {
	a := App{dataDir: t.TempDir(), scanActive: true, scanConnected: true}
	dir := filepath.Join(a.dataDir, "scout")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const data = `{"state":"scanning","players":123,"staff":45,"progress":0.42,"phase":"Reading player records"}`
	if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	status := a.Status()
	reader, ok := status["reader"].(*readerStatus)
	if !ok || reader.State != "scanning" || reader.Progress != 0.42 || reader.Phase != "Reading player records" {
		t.Fatalf("unexpected scan status: %#v", status["reader"])
	}
}

func TestSnapshotArchives(t *testing.T) {
	a := App{dataDir: t.TempDir()}
	path := filepath.Join(a.dataDir, "candidate.json")
	for _, club := range []string{"Old", "New"} {
		data := `{"meta":{"generated":"2026-12-24T10:00:00","manager":"Sam","myClub":"` + club + `","gameDate":"2027-02-01"},"players":[{}],"staff":[{}],"clubs":[{}],"complete":true}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := a.publishScan(path); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := a.ListDumps()
	if err != nil || len(rows) != 2 || rows[0]["club"] != "New" || rows[1]["club"] != "Old" {
		t.Fatal(rows, err)
	}
	if a.DeleteDump("../dump.json", rows[0]["stamp"].(string)) == nil || a.DeleteDump("dump.json", "stale") == nil {
		t.Fatal("unsafe deletion allowed")
	}
	for i := 1; i >= 0; i-- {
		if err := a.DeleteDump(rows[i]["name"].(string), rows[i]["stamp"].(string)); err != nil {
			t.Fatal(err)
		}
		if a.Status()["hasDump"] != (i == 1) {
			t.Fatal("wrong snapshot removed")
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("unrelated file changed", err)
	}
}

func TestUseDumpKeepsPreviousCareer(t *testing.T) {
	a := App{dataDir: t.TempDir()}
	path := filepath.Join(a.dataDir, "candidate.json")
	for _, club := range []string{"First", "Second"} {
		data := `{"meta":{"generated":"2026-12-24T10:00:00","manager":"Sam","myClub":"` + club + `","gameDate":"2027-02-01"},"players":[{}],"staff":[{}],"clubs":[{}],"complete":true}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := a.publishScan(path); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := a.ListDumps()
	if err != nil || len(rows) != 2 {
		t.Fatal(rows, err)
	}
	var old object
	for _, row := range rows {
		if row["club"] == "First" {
			old = row
		}
	}
	if old == nil {
		t.Fatal("previous career was not archived")
	}
	if err := a.UseDump(old["name"].(string), old["stamp"].(string)); err != nil {
		t.Fatal(err)
	}
	active, err := dumpInfo(filepath.Join(a.dataDir, "dump.json"))
	rows, listErr := a.ListDumps()
	if err != nil || listErr != nil || active["club"] != "First" || len(rows) != 2 || a.dumpRevision != 3 {
		t.Fatal(active, rows, a.dumpRevision, err, listErr)
	}
}

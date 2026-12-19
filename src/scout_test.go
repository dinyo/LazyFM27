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

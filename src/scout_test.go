package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanPublication(t *testing.T) {
	a := App{dataDir: t.TempDir()}
	path := filepath.Join(a.dataDir, "candidate.bin")
	good, err := encodeSnapshotBinary(testSnapshotDumpObject())
	if err != nil {
		t.Fatal(err)
	}
	for i, data := range [][]byte{good, []byte("not a snapshot"), good[:len(good)-3]} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		err := a.publishScan(path)
		if (err == nil) != (i == 0) || a.dumpRevision != 1 {
			t.Fatalf("case %d: %v revision %d", i, err, a.dumpRevision)
		}
	}
	if _, err := os.Stat(filepath.Join(a.dataDir, snapshotDBFile)); err != nil {
		t.Fatal(err)
	}
}

func TestStatusIncludesScanProgress(t *testing.T) {
	a := App{dataDir: t.TempDir(), scanActive: true, scanConnected: true}
	dir := filepath.Join(a.dataDir, "scout")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const data = "state=scanning\nplayers=123\nstaff=45\nprogress=0.42\nphase=Reading player records\n"
	if err := os.WriteFile(filepath.Join(dir, "status.txt"), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}

	status := a.Status()
	reader, ok := status["reader"].(*readerStatus)
	if !ok || reader.State != "scanning" || reader.Progress != 0.42 || reader.Phase != "Reading player records" {
		t.Fatalf("unexpected scan status: %#v", status["reader"])
	}
}

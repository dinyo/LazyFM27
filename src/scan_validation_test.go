package main

import (
	"strings"
	"testing"
)

func TestScanValidationRejectsDamagedSnapshots(t *testing.T) {
	valid := benchmarkDump()
	raw, err := encodeSnapshotBinary(valid)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateScan(raw); err != nil {
		t.Fatal(err)
	}
	bad := append([]byte{}, raw[:len(raw)-1]...)
	if err := validateScan(bad); err == nil {
		t.Error("accepted truncated snapshot")
	}
	if err := validateScan([]byte("not a snapshot")); err == nil {
		t.Error("accepted non-binary snapshot")
	}
	missing := benchmarkDump()
	missing["complete"] = false
	raw, _ = encodeSnapshotBinary(missing)
	if err := validateScan(raw); err == nil {
		t.Error("accepted incomplete snapshot")
	}
	noMeta := benchmarkDump()
	noMeta["meta"] = object{"generated": nil}
	raw, _ = encodeSnapshotBinary(noMeta)
	if err := validateScan(raw); err == nil {
		t.Error("accepted snapshot without generation metadata")
	}
	empty := benchmarkDump()
	empty["players"] = []any{}
	raw, _ = encodeSnapshotBinary(empty)
	if err := validateScan(raw); err == nil {
		t.Error("accepted empty players")
	}
	if err := validateScan([]byte(strings.Repeat("\x00", 32))); err == nil {
		t.Error("accepted unknown binary tags")
	}
}

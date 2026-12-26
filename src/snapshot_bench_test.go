package main

import (
	"os"
	"testing"
)

func benchmarkDump() object {
	players := make([]any, 5000)
	for i := range players {
		players[i] = object{
			"id": float64(i + 1), "name": "Player", "ca": 100.0, "pa": 120.0,
			"club": "Town", "div": "League", "posProficiency": object{"ST": 16.0},
			"attrs": object{"Finishing": 14.0, "Pace": 13.0}, "nat": []any{"England"},
		}
	}
	return object{
		"complete": true,
		"meta":     object{"generated": "2026-12-24T10:00:00", "manager": "Sam", "myClub": "Town", "gameDate": "2027-02-01"},
		"players":  players,
		"staff":    []any{object{"id": 9001.0, "name": "Coach"}},
		"clubs":    []any{object{"id": 1.0, "name": "Town", "div": "League"}},
	}
}

func BenchmarkBinarySnapshotRoundTrip(b *testing.B) {
	raw, err := encodeSnapshotBinary(benchmarkDump())
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := decodeSnapshotBinary(raw); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSQLiteSnapshotRoundTrip(b *testing.B) {
	dir := b.TempDir()
	path := dir + "/snapshot.sqlite"
	dump := benchmarkDump()
	for b.Loop() {
		if err := writeSnapshotSQLite(path, dump, "preset"); err != nil {
			b.Fatal(err)
		}
		if _, err := readSnapshotSQLite(path); err != nil {
			b.Fatal(err)
		}
	}
	_ = os.Remove(path)
}

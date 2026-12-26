package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	fastjson "github.com/goccy/go-json"
)

func TestSnapshotEncoding(t *testing.T) {
	for _, n := range []int{0, 1, 1024, 2051} {
		rows := make([]any, n)
		for i := range rows {
			rows[i] = object{"id": float64(i), "name": `José "}],[`}
		}
		dump := object{"complete": true, "meta": object{"generated": true}, "players": rows, "staff": []any{}, "clubs": rows}
		raw, err := encodeSnapshot(dump)
		var result object
		if err != nil || json.Unmarshal(raw, &result) != nil || !reflect.DeepEqual(dump, result) {
			t.Fatalf("snapshot mismatch for %d rows: %v", n, err)
		}
	}
}

func BenchmarkSnapshot(b *testing.B) {
	path := os.Getenv("SNAPSHOT_FILE")
	if path == "" {
		b.Skip("set SNAPSHOT_FILE to a local dump.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	p, err := os.ReadFile("frontend/test/fixtures/default_original.json")
	var data object
	if err != nil || json.Unmarshal(p, &data) != nil {
		b.Fatal("cannot read preset")
	}
	preset, err := compileMetaPreset(data)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for b.Loop() {
		start := time.Now()
		var dump object
		if err := fastjson.Unmarshal(raw, &dump); err != nil {
			b.Fatal(err)
		}
		decoded := time.Now()
		adaptScoutDump(dump)
		enrichDomainClubs(dump)
		ctx := newDomainEnrichmentContext(asObject(dump["meta"]))
		players, staff := asRows(dump["players"]), asRows(dump["staff"])
		ctx.cacheExpirations(players, staff)
		enrichDomainRows(players, func(row object) { enrichPlayerWithContext(row, preset, ctx) })
		enrichDomainRows(staff, func(row object) { enrichStaffWithContext(row, ctx) })
		enriched := time.Now()
		out, err := encodeSnapshot(dump)
		if err != nil {
			b.Fatal(err)
		}
		b.Logf("decode %s, enrich %s, encode %s, bytes %d", decoded.Sub(start), enriched.Sub(decoded), time.Since(enriched), len(out))
	}
}

func BenchmarkListQuery(b *testing.B) {
	path := os.Getenv("SNAPSHOT_FILE")
	if path == "" {
		b.Skip("set SNAPSHOT_FILE to a local dump.json")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		b.Fatal(err)
	}
	var dump object
	if err := json.Unmarshal(raw, &dump); err != nil {
		b.Fatal(err)
	}
	adaptScoutDump(dump)
	app := &App{domainSnapshot: dump}
	request := object{"mode": "players", "sortKey": "ca", "sortDir": -1, "genderPreference": "men"}
	for b.Loop() {
		ids, err := app.ApplyDomainFilters(request)
		if err != nil {
			b.Fatal(err)
		}
		data, err := json.Marshal(ids)
		if err != nil {
			b.Fatal(err)
		}
		b.ReportMetric(float64(len(data)), "bytes/result")
		b.ReportMetric(float64(len(ids)), "rows/result")
	}
}

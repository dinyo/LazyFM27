package main

import (
	"os"
	"reflect"
	"testing"
	"time"
)

func TestFiltersReuseSyncedHistory(t *testing.T) {
	app := &App{domainSnapshot: object{"players": []any{
		object{"id": 1, "name": "One", "ca": 110.0, "_domain": object{}},
		object{"id": 2, "name": "Two", "ca": 120.0, "_domain": object{}},
	}}}
	_, err := app.SetDomainHistory(object{"enabled": true, "map": object{
		"1": []any{100.0, nil, 50.0, 0.0, 0.0},
		"2": []any{115.0, nil, 80.0, 0.0, 1.0},
	}})
	if err != nil {
		t.Fatal(err)
	}
	request := object{
		"mode": "players", "sortKey": "growth", "sortDir": -1,
		"history": object{"enabled": true, "refIdx": 0},
		"filters": object{},
	}
	ids, err := app.ApplyDomainFilters(request)
	if err != nil || !reflect.DeepEqual(ids, []any{1, 2}) {
		t.Fatalf("growth order = %v, %v", ids, err)
	}
	request["filters"] = object{"newOnly": true}
	ids, err = app.ApplyDomainFilters(request)
	if err != nil || !reflect.DeepEqual(ids, []any{2}) {
		t.Fatalf("new players = %v, %v", ids, err)
	}
	request["filters"] = object{}
	request["history"] = object{"enabled": true, "map": object{}}
	ids, err = app.ApplyDomainFilters(request)
	if err != nil || len(ids) != 2 {
		t.Fatalf("explicit empty baseline must remain supported: %v, %v", ids, err)
	}
}

func TestRankCutoffsPreserveTies(t *testing.T) {
	app := &App{domainSnapshot: object{"players": []any{
		object{"ca": 90}, object{"ca": 100}, object{"ca": 90}, object{"ca": 80},
	}}}
	cutoffs, err := app.DomainRankValues(object{
		"metric": "ca", "bands": []any{0.2, 25.0, 50.0, 75.0, 100.0},
	})
	if err != nil || !reflect.DeepEqual(cutoffs, []float64{100, 100, 90, 90, 80}) {
		t.Fatalf("cutoffs = %v, %v", cutoffs, err)
	}
}

func TestHistoryCacheRefreshesAfterWriteAndExternalChange(t *testing.T) {
	app := &App{dataDir: t.TempDir()}
	manager := "Cache test"
	if err := app.HistoryAdd("", manager, "2027-01-01", []historyPlayer{{ID: 1, CA: 100}}); err != nil {
		t.Fatal(err)
	}
	app.HistorySeries(1, "", manager)
	path := app.historyPath("", manager)
	first := app.historyCache[path].data.Players
	app.HistorySeries(1, "", manager)
	if reflect.ValueOf(first).Pointer() != reflect.ValueOf(app.historyCache[path].data.Players).Pointer() {
		t.Fatal("unchanged history was reparsed")
	}
	if err := app.HistoryAdd("", manager, "2027-02-01", []historyPlayer{{ID: 1, CA: 110}}); err != nil {
		t.Fatal(err)
	}
	if got := app.HistorySeries(1, "", manager)["dates"].([]string); len(got) != 2 {
		t.Fatalf("cached history after write = %v", got)
	}
	if err := writeHistory(path, history{Dates: []string{"2028-01-01"}}); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Second)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
	if got := app.HistorySeries(1, "", manager)["dates"].([]string); !reflect.DeepEqual(got, []string{"2028-01-01"}) {
		t.Fatalf("external history change not observed: %v", got)
	}
	if _, err := app.HistoryClear("", manager, "2028-01-01"); err != nil {
		t.Fatal(err)
	}
	if got := app.HistorySeries(1, "", manager)["dates"].([]string); len(got) != 0 {
		t.Fatalf("cached history after clear = %v", got)
	}
}

func TestSaveFilenameHistoriesStaySeparate(t *testing.T) {
	app := App{dataDir: t.TempDir()}
	const playerID = uint32(42)
	for _, sample := range []struct {
		saveName string
		ca       float64
	}{
		{saveName: "Career One.fm", ca: 100},
		{saveName: "Career Two.fm", ca: 145},
	} {
		if err := app.HistoryAdd(sample.saveName, "Same Manager", "2027-01-01", []historyPlayer{{ID: playerID, CA: sample.ca}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, sample := range []struct {
		saveName string
		ca       float64
	}{
		{saveName: "Career One.fm", ca: 100},
		{saveName: "Career Two.fm", ca: 145},
	} {
		entries := app.HistorySeries(playerID, sample.saveName, "Same Manager")["entries"].(historyPoints)
		if got := number(entries["2027-01-01"][0]); got != sample.ca {
			t.Fatalf("%s history got CA %v, want %v", sample.saveName, got, sample.ca)
		}
	}
}

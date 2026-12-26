package main

import (
	"errors"
	"strconv"
	"time"
)

// SyncSnapshotHistory computes the selected history baseline in Go and applies
// it directly to the working snapshot. The renderer only receives dates/refIdx,
// never a 100k-entry patch map.
func (a *App) SyncSnapshotHistory(request object) (object, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	saveName := stringValue(request["saveName"])
	manager := stringValue(request["manager"])
	period := stringValue(request["period"])
	a.historyMu.Lock()
	h := a.cachedHistory(a.historyKey(saveName, manager))
	a.historyMu.Unlock()
	dates := h.Dates
	if len(dates) == 0 {
		dates = []string{}
	}
	if manager == "" || len(dates) < 2 {
		_, _ = a.SetDomainHistory(object{"enabled": false, "map": object{}})
		return object{"dates": dates, "refIdx": 0}, nil
	}
	ref := dates[0]
	switch period {
	case "last":
		ref = dates[len(dates)-2]
	case "all":
	default:
		targetTime := time.Now()
		if raw := stringValue(request["gameDate"]); len(raw) >= 10 {
			if parsed, err := time.Parse("2006-01-02", raw[:10]); err == nil {
				targetTime = parsed
			}
		}
		switch period {
		case "m6":
			targetTime = targetTime.AddDate(0, -6, 0)
		case "y1":
			targetTime = targetTime.AddDate(-1, 0, 0)
		case "season":
			month := targetTime.Month()
			day := 1
			year := targetTime.Year()
			if month < 6 {
				year = year - 1
				month = 6
			} else {
				month = 1
			}
			targetTime = time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
		}
		target := targetTime.Format("2006-01-02")
		ref = dates[0]
		for _, day := range dates {
			if day >= target {
				ref = day
				break
			}
		}
	}
	refIdx := 0
	for i, day := range dates {
		if day == ref {
			refIdx = i
			break
		}
	}
	indexes := make(map[string]int, len(dates))
	for i, day := range dates {
		indexes[day] = i
	}
	historyMap := object{}
	for id, points := range h.Players {
		first := ""
		for day := range points {
			if first == "" || day < first {
				first = day
			}
		}
		day, point := pointAt(points, ref)
		var ca, pa, value any
		if point[0] != nil {
			ca = *point[0]
		}
		if point[1] != nil {
			pa = *point[1]
		}
		if point[2] != nil {
			value = *point[2]
		}
		entry := []any{ca, pa, value, nil, nil}
		if index, ok := indexes[day]; ok {
			entry[3] = index
		}
		if index, ok := indexes[first]; ok {
			entry[4] = index
		}
		historyMap[strconv.FormatUint(uint64(id), 10)] = entry
	}
	if _, err := a.SetDomainHistory(object{"enabled": true, "map": historyMap}); err != nil {
		return nil, err
	}
	return object{"dates": dates, "refIdx": refIdx}, nil
}

// RecordSnapshotHistory stores the loaded snapshot's CA/PA/value baseline.
func (a *App) RecordSnapshotHistory() error {
	if err := a.waitDomainSnapshot(); err != nil {
		return errors.New("snapshot is not loaded")
	}
	a.mu.RLock()
	if a.domainSnapshot == nil {
		a.mu.RUnlock()
		return errors.New("snapshot is not loaded")
	}
	meta := asObject(a.domainSnapshot["meta"])
	players := asRows(a.domainSnapshot["players"])
	saveName := stringValue(meta["saveName"])
	manager := stringValue(meta["manager"])
	date := stringValue(meta["gameDate"])
	if len(date) > 10 {
		date = date[:10]
	}
	points := make([]historyPlayer, 0, len(players))
	for _, player := range players {
		var value *float64
		if v, ok := domainNumber(player["value"]); ok {
			copy := v
			value = &copy
		}
		points = append(points, historyPlayer{
			ID: uint32(asFloat(player["id"])), CA: asFloat(player["ca"]), PA: asFloat(player["pa"]), Value: value,
		})
	}
	a.mu.RUnlock()
	return a.HistoryAdd(saveName, manager, date, points)
}

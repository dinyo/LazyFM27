package main

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
)

type historyPlayer struct {
	ID    uint32
	CA    float64
	PA    float64
	Value *float64
}

type historyPoint [3]*float64
type historyPoints map[string]historyPoint

type history struct {
	Manager string                   `json:"manager"`
	Dates   []string                 `json:"dates"`
	Players map[uint32]historyPoints `json:"players"`
}

type cachedHistory struct {
	info os.FileInfo
	data history
}

// Call with historyMu held. Published histories are immutable; writers read a
// separate copy and invalidate the cache only after a successful write.
func (a *App) cachedHistory(path string) history {
	info, err := os.Stat(path)
	if cached, ok := a.historyCache[path]; ok && err == nil &&
		cached.info.Size() == info.Size() && cached.info.ModTime() == info.ModTime() {
		return cached.data
	}
	h := readHistory(path)
	if err == nil {
		if a.historyCache == nil {
			a.historyCache = make(map[string]cachedHistory)
		}
		a.historyCache[path] = cachedHistory{info: info, data: h}
	}
	return h
}

func (a *App) historyPath(saveName, manager string) string {
	if saveName = strings.ToLower(strings.TrimSpace(saveName)); saveName != "" {
		hash := sha1.Sum([]byte(saveName))
		return filepath.Join(a.dataDir, "history", fmt.Sprintf("save-%x.json", hash[:8]))
	}
	if manager == "" {
		manager = "default"
	}
	words := strings.FieldsFunc(manager, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	})
	slug := strings.ToLower(strings.Join(words, "-"))
	if slug == "" {
		slug = "default"
	}
	hash := sha1.Sum([]byte(manager))
	return filepath.Join(a.dataDir, "history", fmt.Sprintf("%s-%x.json", slug[:min(len(slug), 60)], hash[:4]))
}

func readHistory(path string) history {
	var h history
	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &h) != nil {
			h = history{}
		}
	}
	if h.Dates == nil {
		h.Dates = []string{}
	}
	if h.Players == nil {
		h.Players = make(map[uint32]historyPoints)
	}
	return h
}

func writeHistory(path string, h history) error {
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return writeLocal(path, data)
}

func pointAt(points historyPoints, date string) (day string, point historyPoint) {
	for candidate, value := range points {
		if candidate <= date && candidate > day {
			day, point = candidate, value
		}
	}
	return
}

func number(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

func (a *App) HistoryAdd(saveName, manager, date string, players []historyPlayer) error {
	if manager == "" || len(date) != 10 {
		return nil
	}
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	path := a.historyPath(saveName, manager)
	reset, _ := os.ReadFile(path + ".reset")
	if date <= strings.TrimSpace(string(reset)) {
		return nil
	}
	h := readHistory(path)
	if size := len(h.Dates); size > 0 {
		latest := h.Dates[size-1]
		if latest > date {
			return nil
		}
		if latest == date {
			h.Dates = h.Dates[:size-1]
			for _, points := range h.Players {
				delete(points, date)
			}
		}
	}
	for _, p := range players {
		if p.ID == 0 {
			continue
		}
		points := h.Players[p.ID]
		if points == nil {
			points = make(historyPoints)
			h.Players[p.ID] = points
		}
		day, prev := pointAt(points, date)
		if day == "" || number(prev[0]) != p.CA || number(prev[1]) != p.PA ||
			math.Abs(number(prev[2])-number(p.Value)) > math.Max(10000, number(prev[2])*0.025) {
			points[date] = historyPoint{&p.CA, &p.PA, p.Value}
		}
	}
	h.Manager = manager
	h.Dates = append(h.Dates, date)
	if len(h.Dates) > 120 {
		first := h.Dates[len(h.Dates)-120]
		h.Dates = h.Dates[len(h.Dates)-120:]
		for _, points := range h.Players {
			day, baseline := pointAt(points, first)
			if day != "" {
				points[first] = baseline
			}
			for day := range points {
				if day < first {
					delete(points, day)
				}
			}
		}
	}
	if err := writeHistory(path, h); err != nil {
		return err
	}
	delete(a.historyCache, path)
	return nil
}

func (a *App) HistoryDeltas(saveName, manager string, since *string) object {
	a.historyMu.Lock()
	h := a.cachedHistory(a.historyPath(saveName, manager))
	a.historyMu.Unlock()
	players := make(map[uint32][5]any)
	if since != nil {
		indexes := make(map[string]int, len(h.Dates))
		for index, day := range h.Dates {
			indexes[day] = index
		}
		for id, points := range h.Players {
			first := ""
			for day := range points {
				if first == "" || day < first {
					first = day
				}
			}
			day, point := pointAt(points, *since)
			entry := [5]any{point[0], point[1], point[2], nil, nil}
			if index, ok := indexes[day]; ok {
				entry[3] = index
			}
			if index, ok := indexes[first]; ok {
				entry[4] = index
			}
			players[id] = entry
		}
	}
	return object{"dates": h.Dates, "ref": since, "p": players}
}

func (a *App) HistorySeries(id uint32, saveName, manager string) object {
	a.historyMu.Lock()
	h := a.cachedHistory(a.historyPath(saveName, manager))
	a.historyMu.Unlock()
	entries := h.Players[id]
	if entries == nil {
		entries = historyPoints{}
	}
	return object{"dates": h.Dates, "entries": entries}
}

func (a *App) HistoryClear(saveName, manager, date string) (object, error) {
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	path := a.historyPath(saveName, manager)
	if err := writeLocal(path+".reset", []byte(date)); err != nil {
		return nil, err
	}
	h := history{Manager: manager, Dates: []string{}, Players: make(map[uint32]historyPoints)}
	if err := writeHistory(path, h); err != nil {
		return nil, err
	}
	delete(a.historyCache, path)
	return object{"ok": true}, nil
}

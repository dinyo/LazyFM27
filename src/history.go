package main

import (
	"crypto/sha1"
	"database/sql"
	"fmt"
	"math"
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
	Manager string
	Dates   []string
	Players map[uint32]historyPoints
}

type cachedHistory struct {
	data history
}

func (a *App) cachedHistory(key string) history {
	if _, err := a.stateDB(); err != nil {
		return history{Dates: []string{}, Players: map[uint32]historyPoints{}}
	}
	if a.historyCache != nil {
		if cached, ok := a.historyCache[key]; ok {
			return cached.data
		}
	}
	h := readHistory(key)
	if a.historyCache == nil {
		a.historyCache = make(map[string]cachedHistory)
	}
	a.historyCache[key] = cachedHistory{data: h}
	return h
}

func (a *App) historyKey(saveName, manager string) string {
	if saveName = strings.ToLower(strings.TrimSpace(saveName)); saveName != "" {
		hash := sha1.Sum([]byte(saveName))
		return fmt.Sprintf("save-%x", hash[:8])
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
	return fmt.Sprintf("%s-%x", slug[:min(len(slug), 60)], hash[:4])
}

func readHistory(key string) history {
	h := history{Dates: []string{}, Players: map[uint32]historyPoints{}}
	db, err := appStateDB()
	if err != nil {
		return h
	}
	rows, err := db.Query(`SELECT day FROM history_dates WHERE save_key=? ORDER BY ord`, key)
	if err != nil {
		return h
	}
	for rows.Next() {
		var day string
		if rows.Scan(&day) == nil {
			h.Dates = append(h.Dates, day)
		}
	}
	rows.Close()
	priv, err := db.Query(`SELECT player_id, day, ca, pa, value FROM history_points WHERE save_key=? ORDER BY player_id, day`, key)
	if err != nil {
		return h
	}
	defer priv.Close()
	for priv.Next() {
		var id uint32
		var day string
		var ca, pa, value sql.NullFloat64
		if priv.Scan(&id, &day, &ca, &pa, &value) != nil {
			continue
		}
		points := h.Players[id]
		if points == nil {
			points = historyPoints{}
			h.Players[id] = points
		}
		var point historyPoint
		if ca.Valid {
			n := ca.Float64
			point[0] = &n
		}
		if pa.Valid {
			n := pa.Float64
			point[1] = &n
		}
		if value.Valid {
			n := value.Float64
			point[2] = &n
		}
		points[day] = point
	}
	return h
}

func writeHistory(key string, h history) error {
	db, err := appStateDB()
	if err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	for _, table := range []string{"history_dates", "history_points"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE save_key=?`, key); err != nil {
			tx.Rollback()
			return err
		}
	}
	dates, err := tx.Prepare(`INSERT INTO history_dates(save_key, day, ord) VALUES(?,?,?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	for i, day := range h.Dates {
		if _, err := dates.Exec(key, day, i); err != nil {
			dates.Close()
			tx.Rollback()
			return err
		}
	}
	dates.Close()
	points, err := tx.Prepare(`INSERT INTO history_points(save_key, player_id, day, ca, pa, value) VALUES(?,?,?,?,?,?)`)
	if err != nil {
		tx.Rollback()
		return err
	}
	for id, byDay := range h.Players {
		for day, point := range byDay {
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
			if _, err := points.Exec(key, id, day, ca, pa, value); err != nil {
				points.Close()
				tx.Rollback()
				return err
			}
		}
	}
	points.Close()
	return tx.Commit()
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
	if _, err := a.stateDB(); err != nil {
		return err
	}
	a.historyMu.Lock()
	defer a.historyMu.Unlock()
	key := a.historyKey(saveName, manager)
	resetDay := ""
	if db, err := appStateDB(); err == nil {
		_ = db.QueryRow(`SELECT day FROM history_reset WHERE save_key=?`, key).Scan(&resetDay)
	}
	if date <= strings.TrimSpace(resetDay) {
		return nil
	}
	h := readHistory(key)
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
			points = historyPoints{}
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
	if err := writeHistory(key, h); err != nil {
		return err
	}
	delete(a.historyCache, key)
	return nil
}

func (a *App) HistoryDeltas(saveName, manager string, since *string) object {
	a.historyMu.Lock()
	h := a.cachedHistory(a.historyKey(saveName, manager))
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
	h := a.cachedHistory(a.historyKey(saveName, manager))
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
	key := a.historyKey(saveName, manager)
	db, err := a.stateDB()
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`INSERT INTO history_reset(save_key, day) VALUES(?,?) ON CONFLICT(save_key) DO UPDATE SET day=excluded.day`, key, date); err != nil {
		return nil, err
	}
	h := history{Manager: manager, Dates: []string{}, Players: map[uint32]historyPoints{}}
	if err := writeHistory(key, h); err != nil {
		return nil, err
	}
	delete(a.historyCache, key)
	return object{"ok": true}, nil
}

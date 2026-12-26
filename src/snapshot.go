package main

import (
	"encoding/json"
	"net/http"
	"runtime"
	"sync"

	fastjson "github.com/goccy/go-json"
)

func (a *App) serveSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/snapshot" || r.Method != http.MethodPost {
		http.NotFound(w, r)
		return
	}
	var preset object
	if r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&preset) != nil {
		http.Error(w, "Invalid snapshot preset", http.StatusBadRequest)
		return
	}
	data, err := a.loadSnapshot(preset)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(data)
}

// Encode independent slices in parallel, then join them in snapshot order.
func encodeSnapshot(dump object) ([]byte, error) {
	header := make(object, len(dump))
	for key, value := range dump {
		if key != "players" && key != "staff" && key != "clubs" {
			header[key] = value
		}
	}
	prefix, err := json.Marshal(header)
	if err != nil {
		return nil, err
	}
	type part struct {
		separator string
		rows      []any
		data      []byte
	}
	var parts []part
	for _, key := range []string{"players", "staff", "clubs"} {
		rows := asSlice(dump[key])
		separator := `],"` + key + `":[`
		if len(parts) == 0 {
			separator = separator[1:]
			if len(header) == 0 {
				separator = separator[1:]
			}
		}
		if len(rows) == 0 {
			parts = append(parts, part{separator: separator})
		}
		for len(rows) > 0 {
			n := min(1024, len(rows))
			parts = append(parts, part{separator: separator, rows: rows[:n]})
			rows = rows[n:]
			separator = ","
		}
	}
	workers := min(runtime.GOMAXPROCS(0), 8, len(parts))
	var wait sync.WaitGroup
	var first sync.Once
	for i := range workers {
		wait.Go(func() {
			for j := i; j < len(parts); j += workers {
				p := &parts[j]
				if len(p.rows) == 0 {
					continue
				}
				data, encodeErr := fastjson.MarshalWithOption(p.rows, fastjson.UnorderedMap())
				if encodeErr != nil {
					first.Do(func() { err = encodeErr })
					return
				}
				p.data = data[1 : len(data)-1]
			}
		})
	}
	wait.Wait()
	if err != nil {
		return nil, err
	}
	size := len(prefix) + 1
	for _, p := range parts {
		size += len(p.separator) + len(p.data)
	}
	out := make([]byte, 0, size)
	out = append(out, prefix[:len(prefix)-1]...)
	for _, p := range parts {
		out = append(out, p.separator...)
		out = append(out, p.data...)
	}
	return append(out, ']', '}'), nil
}

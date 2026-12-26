package main

import "net/http"

// The old whole-snapshot JSON endpoint is intentionally gone. All large data is
// stored in SQLite and read through windowed Go queries.
func (a *App) serveSnapshot(w http.ResponseWriter, r *http.Request) {
	http.NotFound(w, r)
}

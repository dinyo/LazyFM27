# Scouting data source (FM 27.2.1)

All scouting views (Players, Shortlist, My Player, Analysis, Best XI,
Staff, Clubs) consume one complete JSON snapshot published to the app.
There is no external-file fallback and no managed catalog API behind it —
the data comes from an on-demand in-process memory reader.

## Current route

- `src/plugin/Reader/` (in-project memory reader)
  locates the person database in memory, cleans it up, and emits
  `players`/`staff`/`clubs` under `meta` with `complete: true`
  (`SnapshotCapture.cs:1799`). `SnapshotCapture` writes a temp file and
  only renames on success, so a failed scan never leaves a partial dump.
- Wails `ScanGame` (`src/app.go:109`) starts the scan over a current-user
  Windows named pipe, validates generation + completion flag + all three
  record arrays (`app.go:204-220`, `domain.go:166`), and only then replaces
  the active dump. Local reload reads the published snapshot; it never
  triggers a scan.
- The finder dedupes identical person vectors and rejects obvious
  non-person vectors with a 32-pointer quick sample before the original
  200-pointer validation; the memory reader itself is read-only.

## Why not the managed/UI routes

Investigated and rejected after metadata + source review (2026-12-19/20):

- `FM.UI.PersonReference` / `ClubReference` expose generic
  property-binding surface, not record getters; `PersonSearchReference`
  / `PersonFilterReference` have no search or enumeration method
  (REA type indices 874/877/1029/1030). `FM.UI.SearchLogic.Search` and
  `TileSearchPanel.Search` are UI candidates, not a catalog API.
- `GameInteropSubsystem.OpenChannel` opens one reference property at a
  time; it does not enumerate the database.
- UI-scraping exporters read visible rows/cells of an already-open list
  (paginated exports get the current page/10,000-result ceiling); no
  third-party code was incorporated.

## Caveats

- Thresholds are sanity checks only: a serialized `complete` flag cannot
  prove every game record was found. Verify club coverage when clubs are
  inferred from person links, and that heap fallback does not capture the
  reader's own buffers.
- The old reader layout verification covers 27.0/27.1 only. Compilation
  and synthetic publication tests do not exercise the live pipe, FM
  memory, or record accuracy — validate on a backup career.
- The dump under `research/fm27-dump` uses a different metadata type
  index (`InteropDataHandler` 1284 vs REA's 1311) and addresses; treat
  its declarations as signature hints only and use the installed binary's
  REA mapping.

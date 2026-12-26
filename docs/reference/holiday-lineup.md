# Holiday lineup (FM 27.2.1)

Trace of `game_plugin.dll` SHA-256
`56F41570FC37EF339E31FA95646B5247C1C3D7FE2AEA69F701A43D17783EB0E5`
(all offsets hex RVAs/member offsets; earlier Holiday notes used a
different image).

## What the trace shows

- `458BAE0` takes the team from `[r9+B0]`; the first-team path checks team
  type `+28` and resolves the manager via `1279670` + virtual slot `698`.
  `458C9A7` tests tactics (`+3F8 & 40`); `458E098` tests selection
  (`+3F8 & 80`), jumping to `458DB4A` when set; when clear, `458DB36` can
  skip to `458DBE1`. A clear checkbox alone does not prove which path ran.
- `458EB4D` reads 26 signed indices from **node +1060** (map value +1038),
  skips −1, bounds-checks the person table at `58D9630`, resolves each
  player via virtual slot `648`, tests slot `2D8` with team/fixture
  context, and moves accepted unique pointers into the local selection
  vector (`[rbp+B50,B58)`), removing them from `[rbp+A70,A78)`.
- `2FD7140` → `23EBDF0` looks a manager up via `2FD2AF0` in the vector at
  `[58CD8D0]+20/+28` (owner at `+78`); the game can allocate on a miss, an
  external observer only reads existing entries.

## Not verified

- The v4 hook at `4594E70` is **not** the final lineup selector — it reads
  a roster candidate vector, scores candidates in three passes, picks up
  to three, and writes three pointers (`[r9]`, `[r9+8]`, `[r9+16]`) with
  scores at `+2CA0/+2CA4/+2CA8`. Do not use it to force a goalkeeper.
- `458FCAB` → `39E5940`, `45926CA`, and `3805490` (via `4590866` /
  `4593A78`) are leads for the final selection stage, not verified
  override points.
- Live A/B (team 537, Holiday inactive): swapping the manual goalkeeper
  exchanged only slots 0↔11 in the Tactics selection array (20 occupied,
  6 empty). That array verifies the input but does not explain or
  override the Holiday XI; the assistant re-picks the XI. Any fix must
  intercept the actual XI result and replace only its goalkeeper — never
  substitute a scout UID for a person index.

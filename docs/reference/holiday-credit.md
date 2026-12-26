# Holiday credit switching (FM 27.2.1)

While the human manager is on holiday, background simulation records match
results against the assistant. LazyFM27 re-points those records at the human
by temporarily substituting the human's person index for the assistant's in
the per-side result record (`[match + 0x70 + side*8] + 0xD0`, the "result
person index") around the native routines that consume it, then restoring
the original value. Career counters themselves are never edited.

Verified on `game_plugin.dll` SHA-256
`56F41570FC37EF339E31FA95646B5247C1C3D7FE2AEA69F701A43D17783EB0E5`
(image size `0x188FF000`). `HolidayCredit.Prepare` (`src/plugin/HolidayCredit.cs`)
hash-verifies the image and each routine's bytes before installing detours;
any mismatch aborts instead of patching an unknown build.

## Routines wrapped

Four result-processing consumers read the same result person index:

| RVA | Size | SHA-256 | Role |
| --- | --- | --- | --- |
| `0x3720420` | `0xb2b` | `866AC0A6...587DD2C` | Match recorder (original) |
| `0x236e850` | `0x84a` | `1E518ABC...E05C33FD` | `GAME_COMP_STATS` — competition stats/awards (match is 3rd arg `r8`) |
| `0xcad3d0` | `0x159c` | `62FB12D4...947956` | Match-event consumer (match is 2nd arg `rdx`) |
| `0x32b2e40` | `0x5a10` | `70F175B4...5DEBE8` | Post-match feedback / press-conference processing (match is 2nd arg, returns int) |

The census scanned every runtime function reading
`[match + 0x70 + side*8] + 0xD0`; these four are all of them. The extra
three beyond the recorder were added after the census.

## Substitution guards

`Resolve` only substitutes when every identity round-trips through the
save's live tables (`src/plugin/HolidayCredit.cs:96-128`):

- Match kind vtable is `0x4cb7d18` or `0x4fddb08`; payload at `+0x18`;
  global lock byte at `image + 0x58d9cd8` must be set.
- Team table (`image + 0x58d9660`) and person table (`image + 0x58d9630`)
  vtables must match (`0x4e443b8` / `0x4e44118`); `Lookup` bounds ids to
  `< 5,000,000` and vector length to `<= 40,000,000`.
- Per side: team vtable `0x4e9e6b8`, owner at `team + 0x80` with vtable
  `0x4e7cf7c` and byte `+0x423` set; human person at `owner + 0x440` with
  vtable `0x4e7cfe8` and `+0x-4 == 0`; `staff != human`; assistant vtable
  `0x4f49ea8` and round-trip `ReadInt32(assistant, 8) == staff`.
- If both sides resolve, neither is substituted (ambiguous).
- `Begin` re-checks `ReadInt32(input) == staff` and `Plugin.Enabled()`
  immediately before writing.

## Verified runtime evidence

- Baseline (backup save, automation/suppression off): a Holiday interval
  credited the assistant one game and one win (`AE/B0/B2 3/2/1 → 4/3/1`);
  the human's record stayed `0/0/0`. The team's `+0x80` still pointed at the
  human owner throughout — only the result-person selection differed.
- With `TestHolidayCredit=true`: handler logged team 537, home, incoming
  manager 2184 substituted to the human and restored; afterwards the human
  measured `AE/B0/B2=1/1/0` and the assistant unchanged at `3/2/1`. One game
  and one win credited to the human instead of the assistant.

## Caveats

- Earlier hypotheses are retired: the `GAME_PERSON` slot extension to
  `+0x400/+0x658` crossed unrelated RTTI (the table at `0x184E12508` ends
  before `+0x38`); the human/staff secondary tables are `0x184E21778` /
  `0x184EECF78` with `+0x658` thunks `0x180FA7860` / `0x181878AE0`.
- Live-match UI bindings (`CurrentManagerFixtureTeam`, assistant-coach
  reference) are separate UI state, not career-history writers; the
  Instant Result route crediting a match is a different path and not
  evidence for Holiday simulation.
- The `MANAGER_RECORDS` pool (`0x183988CD0`, cached at owner `+0x50`)
  increments `+0xAE`/`+0xCC` by side field `+0x2F` — that is where counters
  land, but overriding the result person before processing is the supported
  intervention; do not mutate counters directly.
- Runtime validation is per-feature: recorder verified live; the three
  additional routines still need a Holiday test on a backup save, and
  persistence after reload / other subsystems are not established.

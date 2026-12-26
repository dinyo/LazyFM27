# Playing-time happiness (FM 27.2.1)

Playing-time happiness is a signed native level in `[-100, 100]`, not
minutes or a percentage. It is the `Ppth.valu` property: the FM property
handler at `game_plugin.dll` RVA `0x51386d` calls a producer at
`0x25dffaa`, which invokes service slot `0x2c0` with (player, team,
adjust flag `1`) and sign-extends `AL` at `0x25e0018`.

## Label bands

`PlayingTimeHappinessLongText` (RVA `0x19d39a0`, from `0x516d3a`) selects
groups `0x9f621`–`0x9f633` in `languages.fmf` from `0x19d3bb1`:

| Range | Label |
| --- | --- |
| 75+ | Delighted |
| 50–74 | Very happy |
| 21–49 | Happy |
| −19–20 | Satisfied |
| −29–−20 | Concerned |
| −39–−30 | Unhappy |
| −40 or lower | Alienated |

For −19 through 49 when both recent-match counters are at most 2, FM can
instead show group `0x9f620` (no strong opinion). The snapshot lacks those
counters, so the UI shows the score band only
(`src/frontend/src/lib/playing-time.ts`; `playingTimeScore` accepts
`-100..100`, sentinel values −102/−101 are rejected).

## How the snapshot gets it

Two sources, tagged per player as `playingTimeHappinessSource`:

- `fm-native-level` — `HappinessReceiver.Create`
  (`src/plugin/Reader/HappinessReceiver.cs`) resolves service slot `0x2c0`
  to `0x38b0ea0`, verifying the image, service vtable `0x4e69f68`, the
  entry prologue (`0x57565641`), team club, and per-player identity
  (person vtable `0x4ee6b68`, UID at `OBJ_DUNI`, `PlAddr + 0x288 ==
  PersonAddr`, PL vtable field `0x280`) before each call. Contract byte
  `+0x5c` is only an input to the native call, not the happiness value.
- `bepinex-ui-channel` — `PlayingTimeHappiness.CaptureForScan` scopes
  requests to the manager's club/owner-club players with known squad
  gender (`SnapshotCapture.cs`); the full population is excluded.

## Runtime evidence

Two scans 24 s apart returned identical levels for 88 scoped players
(including 22 owned players at other clubs) out of 46,616; e.g. Rico Lewis
54, Jérémy Doku 34, Erling Haaland 24 on both scans.

## Retired channel hypotheses

- `GameInteropSubsystem.UpdateChannelData` (RVA `0x341d30`) is outbound
  (appends a kind-4 action); inbound values arrive via
  `InteropDataHandler.OnChannelDataChanged` (handled through
  `PlayingTimeHappiness.ObserveReplies`), not via `UpdateChannelData`.
- The `ReadOnlySpan<ulong>` delegate conversion failure
  (`DelegateSupport.ConvertDelegate`) is avoided by observing the
  four-argument handler directly; stub tests exercise batch/index/
  generation isolation only and do not prove native throughput.

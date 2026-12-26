# Transfer value / minimum bid (FM 27.2.1)

**No exact pre-offer acceptance amount is supportable yet.** Do not present
market value, asking price, a release clause, or a computed offer value as
a seller's guaranteed minimum. The app's `minimumBidEstimate`
(`src/frontend/src/lib/transferEstimate.ts`) is a listed-club asking-price
estimate only, and its title says so.

## Why examined candidates fail

Addresses below are RVAs in the verified FM 27.2.1 `game_plugin.dll`
(SHA-256 `56F41570...A43D17783EB0E5`); VA = `0x180000000 + RVA`.

- **Debug binding lead (unverified).** `DebugMaxAcceptableTransferValue`
  (property `1148474739` / `0x44745573`; distinct
  `DebugMaxDesiredTransferValue` `1231377517`) is registered on
  `FM.UI.PersonReference`. Its native dispatch case at `0x507510` routes to
  `0x530B30`, whose body is only `mov al, 1; ret` — recognized, but no
  monetary value is computed. The debug properties share stub branch
  `0x5123A3` (`0x52FF30`, return true without filling output). A read-only
  probe (`src/plugin/DebugTransferValueProbe.cs`) now observes the correct
  inbound path — `InteropDataHandler.OnChannelDataChanged` (four args),
  `SendRequests`, `ProcessReplies` pumped on the Unity thread, channel
  closed after reply/timeout — but no live value, units, or seller/buyer
  semantics have been verified. Earlier probes patched the outbound
  `UpdateChannelData` and/or never pumped replies; their silence was not
  evidence either way.
- **Offer slot `+0x80` (`0x1DB3E10`).** Shared by `FULL_TRANSFER_OFFER`
  (`0x510F0E8`), `TRANSFER_OFFER` (`0x4F80478`), and `LOAN_OFFER`
  (`0x4FDEA78`). It computes a composite offer value by iterating term
  collections; `0xD3D440` compares two *existing* offers with it (95%
  rule: `0xD3D80B`), and callers at `0xD54880`, `0xD54F4E`, `0xDB726D`,
  `0x294B1DF`, `0x294B5DC` pass `DL=1` vs `EDX=0` — context-dependent,
  offer-processing only. Not a seller-floor query (`TRADE_OFFER` uses
  `0x1B6A5C0`).
- **Decision helpers are not getters.** `0xDB67A0` (caps against `+0x3C`,
  `0.90` factors, writes status bytes `+0x86`/`+0x88`), `0xDBDB90`,
  `0x1174410`, `0xFA2B70`, `0x1DB3660` (caches `+0x50`, flags `+0x8E`):
  all mutate offer/cache state. `0x3E553C0`
  (`CLUB_HAS_OR_CAN_ACCEPT_TRANSFER_OFFER_FOR_PLAYER`) returns a small
  rule/status result (`0/1/2`), not money. The `TRANSFER_MANAGER`
  interface (`0x4E5AA90`/`0x4E5AAA8`/`0x4E5AAD8`, +0x18 has 30 entries)
  shows no scalar cash-boundary slot.

## FM24 pattern (method only, no reusable addresses)

Verified on FM24: build a temporary cash-only offer with a
buyer-specific candidate, run the native offer evaluator, and report a
boundary only when cash is unchanged with no extras/exchanges while one
unit less fails that test (sampled: counter at candidate + 1). The
evaluator's boolean alone is insufficient. FM27 equivalents remain
unmapped: `0x390F190` installs the FULL_TRANSFER_OFFER vtable; `0x1DAF780`
stores args 2/3/5 at `+38/+40/+50` with cash at `+58`; `0xD62310` mirrors
the FM24 `-1` check (`0xD62481`) and calls `0x16B2530` with trailing
`-1,0,0,0`; `0xD62825` calls `0x390F8B0`. A Unicorn 5-instruction check at
`0xD6282A` reproduced demand−1 vs demand/demand+1 branches for three
demands — the signed comparison only. Constructor/state-init writes,
buyer/seller field roles, effective-cash conversion, and side-effect
isolation are unverified; no live evaluation has been made.

## Next step

Identify FM27's offer constructor/state initializer and all object/global
writes, then validate a temporary-instance boundary read-only in a live
career before exposing any amount.

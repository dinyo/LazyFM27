# Contract type reader (FM 27.2.1)

The player snapshot exports a classified `contractType` where native evidence
supports it. Unknown/new enum values remain unclassified; missing snapshot fields
must not be inferred from wage, club, or expiry.

## Native evidence

- GameAssembly property registration at RVA `0x5076DB` maps `ContractType` to
  `0x4B324C73`. The native handler at `0x31FF23` reads `Ctyp` (`0x43747970`).
  `Ctyp` describes the contract object's class, not employment: FULL_CONTRACT's
  virtual getter `+0x88` returns zero. Do not treat it as a stored employment byte.
- `ContractStatusWithType` is property `0x51324F66`. The handler at `0x3203CC`
  reads both `Ctyp` and `Csts` (`0x43737473`) before calling the formatter
  `0x1B5F990`.
- FULL_CONTRACT's Csts setter at `0x247268B` writes byte `+0xC3`. Its virtual
  getter `+0xD0` is `0x326680`, which reads that same byte.
- The caller passes `Csts` in `r9d` at `0x32052A`. The formatter selects
  text key `0x43E72` for status 2. FM's `ui-datacollections_assets_all.bundle`
  lists `contract-non-contract_small` at index 2 after full-time and part-time.
  `PlayerStatusFlag.OutOfContract` (18) belongs to a separate enum.
- The formatter's date comparison at `0x1B5FCC5` masks the packed date with
  `0xFFFF01FF` and compares to `0x076C0002` (year 1900, day 2), identifying its
  rolling/month-to-month branch for `Csts` values 0 and 1.
  `FmDateIso` already excludes pre-2000 sentinel dates, so rolling contracts do
  not become false expired contracts.

`research/inspect_contract_properties.py` reproduces the managed-property ID
lookup using the installed metadata and GameAssembly without executing game code.
`research/trace_transfer.py` can inspect the native RVAs above.

Expired and Non-contract match by OR. The separate expiry dropdown narrows
the result. Removed checkbox values are ignored in saved filters.

Live validation against in-game contract labels is still required after building
and loading the updated plugin and scanning again; old snapshots lack this data.

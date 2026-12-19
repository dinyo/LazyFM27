# Tests

Run with `npm test` (`node --test test/*.test.js`). No test framework and no
extra dependencies: Node's built-in `node:test` and `node:assert/strict`.

## Importing TypeScript from `node:test`

The renderer modules under `src/` are TypeScript with extensionless relative
imports, which Node cannot resolve on its own. Tests that import them register a
small module resolve hook first:

```js
import { registerHooks } from 'node:module';

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.startsWith('.') && !/\.(ts|js|json|node)$/.test(specifier)) {
      try {
        return next(`${specifier}.ts`, context);
      } catch {
        /* fall through to the default resolution */
      }
    }
    return next(specifier, context);
  },
});

globalThis.window = { api: {} };

const { state } = await import('../src/stores/state.ts');
const lib = await import('../src/lib/some-module.ts');
```

The `globalThis.window` stub satisfies the store/bridge import chain, which reads
`window.api` at module load. The same hook is duplicated at the top of each
TypeScript-importing test file because `registerHooks` is per-process and every
test file runs in its own process. Copy that block verbatim into new files; do
not add a loader dependency.

Plain-JS modules (for example `src/lib/parse-core.js`) need none of this and can
be imported directly.

## Test state

`state` is a singleton reactive store. Tests that read currency, wage period or
`metaViewPos` should set and restore the fields they touch, and clear
`state.meta`, `state.players` and the per-player `_meta*` caches where a stale
cache would hide a result.

## Files

- `data.test.js` — dump parser and reader-shaped adapter (plain JS).
- `adapter-partial.test.js` — adapter tolerance for sparse reader records.
- `format.test.js` — money, wage, date formatting and `parseMoney`.
- `models.test.js` — meta/role scores, projection, team groups and staff stars.
- `analysis.test.js` — Hungarian solver, lineups, formations, club lists.
- `analysis-extra.test.js` — extra coverage for sparse players and helpers.

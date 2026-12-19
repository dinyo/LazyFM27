import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const source = await readFile(new URL('../src/lib/presets.ts', import.meta.url), 'utf8');
const originalData = JSON.parse(await readFile(new URL('../src/presets/default_original.json', import.meta.url), 'utf8'));

test('built-in presets use the requested display order and labels', () => {
  const entries = [...source.matchAll(/key: '(default_[^']+)',\s+label: '([^']+)'/g)].map((match) => [
    match[1],
    match[2],
  ]);
  assert.deepEqual(entries, [
    ['default_meta_v2', 'FM27 Meta v2'],
    ['default_new_method', 'Default Method (Legacy)'],
    ['default_original', 'FMArena Weight'],
    ['default_gk_mod', 'FMArena - GK Calibrated'],
  ]);
});

test('built-in JSON weights and legacy saved preset selection remain compatible', () => {
  assert.match(source, /import original from '\.\.\/presets\/default_original\.json';/);
  assert.match(source, /builtIns\.find\(\(b\) => b\.data\.name === initial\.name\)\?\.key/);
  assert.ok(originalData.position_weights);
});

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';

const source = await readFile(new URL('../src/lib/presets.ts', import.meta.url), 'utf8');
const originalData = JSON.parse(await readFile(new URL('../src/presets/default_original.json', import.meta.url), 'utf8'));

async function presetServer(t) {
  const { default: retired } = await import('./fixtures/meta_v2.ts');
  const { createServer } = await import('vite');
  const server = await createServer({
    configFile: false, server: { middlewareMode: true, watch: null, hmr: false },
    optimizeDeps: { noDiscovery: true },
  });
  t.after(() => server.close());
  let saved = JSON.stringify(retired);
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: {
    getItem: key => key === 'fm27ms_meta_preset' ? saved : null,
    setItem: (key, value) => { if (key === 'fm27ms_meta_preset') saved = value; },
  } });
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'localStorage', previous);
    else delete globalThis.localStorage;
  });
  return server;
}

test('a saved v2 selection switches to Match Lab on startup', async t => {
  const server = await presetServer(t);
  const presets = await server.ssrLoadModule('/src/lib/presets.ts');
  assert.equal(presets.activeKey.value, 'default_match_lab');
  assert.equal(JSON.parse(localStorage.getItem('fm27ms_meta_preset')).name, 'FM27 Match Lab');
});

test('preset completion refreshes cached squad views, selected player and sorted rows', async t => {
  const server = await presetServer(t);
  const { markRaw, computed } = await import('vue');
  const { state, applyFilters } = await server.ssrLoadModule('/src/stores/state.ts');
  const presets = await server.ssrLoadModule('/src/lib/presets.ts');
  const pending = Promise.withResolvers();
  globalThis.window = { api: { host: 'wails', setDomainPreset: () => pending.promise } };
  t.after(() => { delete globalThis.window; });
  state.dataReady = true;
  state.sortKey = 'meta';
  state.sortDir = -1;
  state.players = state.allPlayers = markRaw([
    { id: 1, name: 'A', _domain: { meta: 40 } },
    { id: 2, name: 'B', _domain: { meta: 20 } },
  ]);
  state.selected = state.players[0];
  const squad = computed(() => state.players.map(p => p._domain.meta));
  applyFilters();
  await Promise.resolve();
  const next = presets.builtIns[1];
  const change = presets.applyPreset(next.data, next.key);
  assert.deepEqual(squad.value, [40, 20]);
  assert.deepEqual(state.filtered.map(p => p.id), [1, 2]);
  pending.resolve({ 1: { meta: 10 }, 2: { meta: 30 } });
  await change;
  assert.deepEqual(squad.value, [10, 30]);
  assert.equal(state.selected._domain.meta, 10);
  assert.deepEqual(state.filtered.map(p => p.id), [2, 1]);
  assert.equal(presets.activeKey.value, next.key);
});

test('built-in presets use the requested display order and labels', () => {
  const entries = [...source.matchAll(/key: '(default_[^']+)',\s+label: '([^']+)'/g)].map((match) => [
    match[1],
    match[2],
  ]);
  assert.deepEqual(entries, [
    ['default_match_lab', 'FM27 Match Lab'],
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

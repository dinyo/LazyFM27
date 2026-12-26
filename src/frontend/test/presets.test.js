import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';


async function presetServer(t) {
  const { default: retired } = await import('./fixtures/meta_v2.ts');
  const { createServer } = await import('vite');
  const server = await createServer({
    configFile: false, server: { middlewareMode: true, watch: null, hmr: false },
    optimizeDeps: { noDiscovery: true },
  });
  t.after(() => server.close());
  const saved = new Map([['fm27ms_meta_preset', JSON.stringify(retired)]]);
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'localStorage');
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: {
    getItem: key => saved.get(key) ?? null,
    setItem: (key, value) => saved.set(key, value),
  } });
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'localStorage', previous);
    else delete globalThis.localStorage;
  });
  return server;
}

test('projection defaults to new, persists separately and survives a preset reload', async t => {
  const server = await presetServer(t);
  const presets = await server.ssrLoadModule('/src/lib/presets.ts');
  const modes = [];
  globalThis.window = { api: { setDomainPreset: async p => { modes.push(p.projection_mode); } } };
  t.after(() => { delete globalThis.window; });
  presets.initPresets();
  assert.equal(window.__lazyfmDomainPreset.projection_mode, 'new');
  await presets.changeProjection('legacy');
  assert.equal(localStorage.getItem('fm27ms_projection_mode'), 'legacy');
  assert.equal(presets.projectionMode.value, 'legacy');
  assert.equal(window.__lazyfmDomainPreset.projection_mode, 'legacy');
  assert.equal(JSON.parse(localStorage.getItem('fm27ms_meta_preset')).projection_mode, undefined);
  await presets.applyPreset(presets.activePreset.value, presets.activeKey.value);
  await presets.changeProjection('new');
  assert.deepEqual(modes, ['legacy', 'legacy', 'new']);
});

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
  const next = { key: 'custom', data: { ...presets.builtIns[0].data, name: 'Custom' } };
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

for (const key of ['original', 'gk_mod', 'new_method']) {
  test(`retired ${key} migrates to the only built-in preset`, async t => {
    const server = await presetServer(t);
    const old = JSON.parse(await readFile(new URL(`./fixtures/default_${key}.json`, import.meta.url), 'utf8'));
    localStorage.setItem('fm27ms_meta_preset', JSON.stringify(old));
    const presets = await server.ssrLoadModule('/src/lib/presets.ts');
    assert.deepEqual(presets.builtIns.map(b => b.key), ['default_match_lab']);
    assert.equal(presets.activeKey.value, 'default_match_lab');
    assert.equal(presets.activePreset.value.group_scale.DM, presets.activePreset.value.group_scale.ST);
  });
}

test('edited Match Lab weights survive migration', async t => {
  const server = await presetServer(t);
  const { default: data } = await import('../src/presets/match_lab.ts');
  localStorage.setItem('fm27ms_meta_preset', JSON.stringify({ ...data, baseline: 9 }));
  const presets = await server.ssrLoadModule('/src/lib/presets.ts');
  assert.equal(presets.activeKey.value, 'custom');
  assert.equal(presets.activePreset.value.baseline, 9);
});

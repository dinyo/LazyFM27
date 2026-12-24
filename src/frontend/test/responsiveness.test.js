import { test } from 'node:test';
import assert from 'node:assert/strict';
import { registerHooks } from 'node:module';
import { createRenderer, defineComponent, h, KeepAlive, markRaw, nextTick, ref, watch } from 'vue';

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.startsWith('.') && !/\.(ts|js|json|node)$/.test(specifier)) {
      try { return next(`${specifier}.ts`, context); } catch {}
    }
    return next(specifier, context);
  },
});
globalThis.window = { api: { host: 'wails' } };
const { state, applyFilters, rowsById, loadHistory } = await import('../src/stores/state.ts');
const { applyDomainResults } = await import('../src/lib/models.ts');
const { activeWatch } = await import('../src/lib/activeWatch.ts');
const flush = async () => {
  await nextTick();
  await new Promise(resolve => setImmediate(resolve));
};

test('desktop list filtering and sorting use local rows without native requests', async () => {
  const requests = [];
  window.api.applyDomainFilters = request => new Promise(resolve => requests.push({ request, resolve }));
  state.players = markRaw([{ id: 1, name: 'Old' }, { id: 2, name: 'New' }]);
  state.dataReady = true;
  state.filtered = [];
  state.hist = { map: new Map([[1, [100, 120, null, 0, 0]]]), dates: ['a', 'b'], refIdx: 0 };
  applyFilters();
  applyFilters();
  await flush();
  assert.equal(requests.length, 0);
  assert.deepEqual(state.filtered.map(p => p.id), [1, 2]);

  state.filters.search = 'New';
  applyFilters();
  applyFilters();
  await flush();
  assert.equal(requests.length, 0);
  assert.deepEqual(state.filtered.map(p => p.id), [2]);
  assert.equal(state.filtersLoading, false);
  state.filters.search = '';
  state.sortKey = 'name';
  state.sortDir = 1;
  applyFilters();
  await flush();
  assert.deepEqual(state.filtered.map(p => p.id), [2, 1]);
});

test('ability sorting preserves ties, negative ratings and missing values; repeat queries reuse rows', async () => {
  state.players = markRaw([90, null, -5, 90, 150].map((pa, i) => ({ id: i + 1, name: 'Player', pa })));
  state.filters.paMin = -10;
  state.sortKey = 'pa';
  state.sortDir = -1;
  applyFilters();
  await flush();
  assert.deepEqual(state.filtered.map(p => p.id), [5, 1, 4, 3, 2]);
  const first = state.filtered;
  applyFilters();
  await flush();
  assert.equal(state.filtered, first);
  state.sortDir = 1;
  applyFilters();
  await flush();
  assert.deepEqual(state.filtered.map(p => p.id), [3, 1, 4, 5, 2]);
  state.filters.paMin = 0;
});

test('position columns use the exact reference and sort numeric Meta and PA independently', async () => {
  const { allMetaColumns, metaPositionColumn } = await import('../src/lib/metaColumns.ts');
  assert.equal(allMetaColumns.length, 28);
  assert.deepEqual([0, 13, 14, 27].map(i => allMetaColumns[i].label), ['GK', 'ST', 'PA GK', 'PA ST']);
  state.players = markRaw([2, -3, 10].map((value, i) => ({
    id: i + 1, name: 'Player', _domain: { metaPosition: 'AMC', metaGroup: 'AM',
      metaByPosition: { ST: value }, metaPaByPosition: { ST: 20 - value } },
  })));
  assert.equal(metaPositionColumn.sortValue(state.players[0]), 'AMC');
  state.metaViewPos = 'ST';
  assert.equal(metaPositionColumn.sortValue(state.players[0]), 'ST');
  state.metaViewPos = null;
  state.sortDir = -1;
  for (const [key, expected] of [['meta_ST', [3, 1, 2]], ['meta_pa_ST', [2, 1, 3]]]) {
    state.sortKey = key;
    applyFilters();
    await flush();
    assert.deepEqual(state.filtered.map(p => p.id), expected);
  }
});

test('row indexes are reused and patches target both players and staff', () => {
  const player = { id: 1 };
  const staff = { id: 2 };
  state.allPlayers = markRaw([player]);
  state.staff = markRaw([staff]);
  assert.equal(rowsById(state.allPlayers), rowsById(state.allPlayers));
  applyDomainResults({ 1: { detailsReady: true }, 2: { growth: 3 } });
  assert.equal(player._domain.detailsReady, true);
  assert.equal(staff._domain.growth, 3);
  state.allPlayers = markRaw([{ id: 3 }]);
  assert.equal(rowsById(state.allPlayers).has('1'), false);
});

test('history baseline is reused until period or snapshot changes', async () => {
  let reads = 0;
  let syncs = 0;
  state.meta = { manager: 'Manager' };
  window.api.historyDeltas = async (_manager, ref) => {
    reads++;
    return { dates: ['2027-01-01', '2027-02-01'], p: ref ? { 1: [100, 120, null, 0, 0] } : {} };
  };
  window.api.setDomainHistory = async () => { syncs++; return {}; };
  await Promise.all([loadHistory(), loadHistory()]);
  await loadHistory();
  assert.equal(reads, 2);
  assert.equal(syncs, 1);
  state.histPeriod = 'all';
  await loadHistory();
  assert.equal(reads, 4);
  state.players = markRaw([...state.players]);
  await loadHistory();
  assert.equal(reads, 6);
});

test('cached view watchers pause while hidden and catch up on activation', async () => {
  const detach = node => {
    if (node.parent) node.parent.children.splice(node.parent.children.indexOf(node), 1);
  };
  const node = () => ({ children: [], parent: null });
  const renderer = createRenderer({
    createElement: node, createText: node, createComment: node,
    setText() {}, setElementText() {}, patchProp() {},
    insert(child, parent) { detach(child); child.parent = parent; parent.children.push(child); },
    remove: detach,
    parentNode: node => node.parent,
    nextSibling: () => null,
  });
  const visible = ref(true);
  const input = ref(0);
  const calls = [];
  const View = defineComponent({
    setup() {
      activeWatch(watch(input, value => calls.push(value), { immediate: true }));
      return () => h('div');
    },
  });
  const app = renderer.createApp({
    setup: () => () => h(KeepAlive, null, { default: () => visible.value ? h(View) : null }),
  });
  app.mount(node());
  await nextTick();
  visible.value = false;
  await nextTick();
  input.value = 1;
  input.value = 2;
  await nextTick();
  assert.deepEqual(calls, [0]);
  visible.value = true;
  await nextTick();
  assert.deepEqual(calls, [0, 2]);
  app.unmount();
});

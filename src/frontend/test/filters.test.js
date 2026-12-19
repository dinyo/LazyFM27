import { test } from 'node:test';
import assert from 'node:assert/strict';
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

const { state, applyFilters } = await import('../src/stores/state.ts');
const models = await import('../src/lib/models.ts');

test('staff recruitability is enabled by default', () => {
  assert.equal(state.filters.recruitableOnly, true);
});

function player(id, { posArr = [], posProficiency, age = 20 } = {}) {
  return { id, name: `Player ${id}`, age, posArr, posProficiency };
}

function apply(players, filters) {
  state.mode = 'players';
  state.players = players;
  Object.assign(state.filters, {
    pos: [],
    posMinProf: 15,
    ageMin: 0,
    ageMax: 99,
    ...filters,
  });
  applyFilters();
  return state.filtered.map((p) => p.id);
}

test('minimum proficiency filters selected positions without disturbing other filters', () => {
  const players = [
    player(1, { posArr: ['DC'], posProficiency: { DC: 17 } }),
    player(2, { posArr: ['DC'], posProficiency: { DC: 14 } }),
    player(3, { posArr: ['DC'], posProficiency: { DC: 19 }, age: 17 }),
  ];

  assert.deepEqual(apply(players, { pos: ['DC'], posMinProf: 15, ageMin: 18 }), [1]);
  assert.deepEqual(apply(players, { pos: ['DC'], posMinProf: 18, ageMin: 18 }), []);
  assert.deepEqual(apply(players, { pos: [], posMinProf: 18, ageMin: 18 }), [1, 2]);
});

test('legacy position arrays are used when proficiency data is absent or empty', () => {
  const players = [
    player(1, { posArr: ['DC'] }),
    player(2, { posArr: ['DC'], posProficiency: {} }),
    player(3, { posArr: ['DL'], posProficiency: { DL: 18 } }),
  ];

  assert.deepEqual(apply(players, { pos: ['DC'], posMinProf: 20 }), [1, 2]);
  assert.deepEqual(apply(players, { pos: ['DC'], posMinProf: 15 }), [1, 2]);
});

test('proficiency-only data does not infer an unrecorded position from legacy positions', () => {
  const players = [
    player(1, { posArr: ['DC'], posProficiency: { DL: 18 } }),
  ];

  assert.deepEqual(apply(players, { pos: ['DC'], posMinProf: 15 }), []);
});

test('minimum proficiency follows superscout24 parseInt semantics', () => {
  const players = [
    player(1, { posArr: ['DC'], posProficiency: { DC: 15 } }),
    player(2, { posArr: ['DC'], posProficiency: { DC: 16 } }),
  ];

  assert.deepEqual(apply(players, { pos: ['DC'], posMinProf: '15.9' }), [1, 2]);
});

test('removed filter groups no longer affect player results', () => {
  const players = [
    {
      ...player(1),
      height: 160,
      foot: 'Left',
      value: 1_000_000,
      fee: 500_000,
      wage: 1_000,
      attrs: { acceleration: 5 },
    },
    {
      ...player(2),
      height: 200,
      foot: 'Right',
      value: 100_000_000,
      fee: 50_000_000,
      wage: 100_000,
      attrs: { acceleration: 20 },
    },
  ];

  assert.deepEqual(apply(players, {
    wonderkidOnly: true,
    role: 'af',
    heightMin: 190,
    heightMax: 210,
    foot: 'Right',
    valueMax: 2_000_000,
    feeMax: 1_000_000,
    wageMax: 2_000,
    advF: [{ k: 'acceleration', min: 19, max: null }],
  }), [1, 2]);
});

test('position proficiency can include positions omitted from the display list', () => {
  const players = [
    player(1, { posArr: ['DC'], posProficiency: { DC: 20, ST: 18 } }),
    player(2, { posArr: ['DC'], posProficiency: { DC: 20, ST: 14 } }),
  ];

  assert.deepEqual(apply(players, { pos: ['ST'], posMinProf: 15 }), [1]);
});

test('meta range follows the selected show-meta position, not the best position', () => {
  const attrs = Object.fromEntries(Object.keys(models.ATTR_LABEL).map((key) => [key, 12]));
  const p1 = {
    id: 1,
    name: 'Player 1',
    posArr: ['DC', 'ST'],
    posProficiency: { DC: 20, ST: 10 },
    attrs,
  };
  const p2 = {
    id: 2,
    name: 'Player 2',
    posArr: ['DC', 'ST'],
    posProficiency: { DC: 20, ST: 16 },
    attrs: { ...attrs },
  };

  state.metaViewPos = 'ST';
  const p1St = models.metaScore(p1);
  const p2St = models.metaScore(p2);
  assert.ok(p1St != null && p2St != null && p2St > p1St);
  const minimum = (p1St + p2St) / 2;
  assert.deepEqual(apply([p1, p2], { metaMin: minimum, metaMax: 99 }), [2]);

  state.metaViewPos = 'DC';
  assert.deepEqual(apply([p1, p2], { metaMin: minimum, metaMax: 99 }), [1, 2]);
  state.metaViewPos = null;
});

test('legacy shortlist-only state does not filter staff rows', () => {
  state.mode = 'staff';
  state.staff = [
    { id: 101, name: 'Staff member 101' },
    { id: 102, name: 'Staff member 102' },
  ];
  state.shortlist.clear();
  Object.assign(state.filters, {
    search: '',
    ageMin: 0,
    ageMax: 99,
    caMin: 0,
    caMax: 999,
    paMin: 0,
    paMax: 999,
    shortlistOnly: true,
    recruitableOnly: false,
    pos: [],
    heightMin: 0,
    heightMax: 999,
    foot: '',
  });

  applyFilters();

  assert.deepEqual(state.filtered.map((p) => p.id), [101, 102]);
});

test('staff role filter matches any preferred FM27 job family', () => {
  state.mode = 'staff';
  state.staff = [
    { id: 201, name: 'Tied staff', prefJob: [1, 2] },
    { id: 202, name: 'Goalkeeping coach', prefJob: [5] },
    { id: 203, name: 'Performance analyst', jobId: 60 },
    { id: 204, name: 'Board member', prefJob: [8] },
  ];
  Object.assign(state.filters, {
    search: '',
    ageMin: 0,
    ageMax: 99,
    caMin: 0,
    caMax: 999,
    paMin: 0,
    paMax: 999,
    staffRole: 'Coach',
    recruitableOnly: false,
    shortlistOnly: false,
    pos: [],
    heightMin: 0,
    heightMax: 999,
    foot: '',
  });

  applyFilters();

  assert.deepEqual(state.filtered.map((p) => p.id), [201]);
});

test('staff default recruitable filter excludes the FM27 board family', () => {
  state.mode = 'staff';
  state.staff = [
    { id: 205, name: 'Coach', prefJob: [2] },
    { id: 206, name: 'Board member', prefJob: [8] },
  ];
  Object.assign(state.filters, {
    search: '',
    ageMin: 0,
    ageMax: 99,
    caMin: 0,
    caMax: 999,
    paMin: 0,
    paMax: 999,
    staffRole: '',
    recruitableOnly: true,
    shortlistOnly: false,
    pos: [],
    heightMin: 0,
    heightMax: 999,
    foot: '',
  });

  applyFilters();

  assert.deepEqual(state.filtered.map((p) => p.id), [205]);
});

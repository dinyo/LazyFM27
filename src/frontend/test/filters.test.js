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

const { state, applyFilters, remoteRowsRequest } = await import('../src/stores/state.ts');
const { contractTypesDraft } = await import('../src/lib/contractTypes.ts');
const models = await import('../src/lib/models.ts');
const { nextTick } = await import('vue');

test('player tabs keep independent sort columns and directions', async () => {
  const switchTab = async (mode) => {
    state.mode = mode;
    await nextTick();
  };
  state.sortKey = 'name';
  state.sortDir = 1;
  await switchTab('shortlist');
  assert.equal(state.sortKey, 'ca');
  assert.equal(state.sortDir, -1);
  state.sortKey = 'age';
  state.sortDir = 1;
  await switchTab('myplayer');
  assert.equal(state.sortKey, 'ca');
  assert.equal(state.sortDir, -1);
  state.sortKey = 'pa';
  state.sortDir = -1;
  await switchTab('players');
  assert.equal(state.sortKey, 'name');
  assert.equal(state.sortDir, 1);
  await switchTab('shortlist');
  assert.equal(state.sortKey, 'age');
  assert.equal(state.sortDir, 1);
  await switchTab('myplayer');
  assert.equal(state.sortKey, 'pa');
  assert.equal(state.sortDir, -1);
  await switchTab('players');
  state.sortKey = 'ca';
  state.sortDir = -1;
});

test('desktop remote request tracks filter changes reactively', async () => {
  const { computed } = await import('vue');
  const request = computed(() => remoteRowsRequest('players'));
  assert.equal(request.value.filters.search, '');
  try {
    state.filters.search = 'Arsenal';
    assert.equal(request.value.filters.search, 'Arsenal');
  } finally {
    state.filters.search = '';
    assert.equal(request.value.filters.search, '');
  }
});

test('staff recruitability is enabled by default', () => {
  assert.equal(state.filters.recruitableOnly, true);
});

test('name sorting can use the first name or the final word without changing display names', () => {
  const rows = [
    { id: 1, name: 'Adam Zebra' },
    { id: 2, name: 'Zoe Adams' },
    { id: 3, name: 'Pelé' },
  ];
  state.sortKey = 'name';
  state.sortDir = 1;
  try {
    state.nameSort = 'first';
    assert.deepEqual(apply(rows, {}), [1, 3, 2]);
    state.nameSort = 'last';
    assert.deepEqual(apply(rows, {}), [2, 3, 1]);
    state.sortDir = -1;
    assert.deepEqual(apply(rows, {}), [1, 3, 2]);
    assert.equal(rows[0].name, 'Adam Zebra');
  } finally {
    state.nameSort = 'first';
    state.sortKey = 'ca';
    state.sortDir = -1;
  }
});

test('playing-time sorting uses numeric score values, with missing scores last', () => {
  const rows = [
    { id: 1, name: 'Nine', playingTimeHappiness: '9' },
    { id: 2, name: 'Fifty four', playingTimeHappiness: '54' },
    { id: 3, name: 'Negative', playingTimeHappiness: '-10' },
    { id: 4, name: 'Missing', playingTimeHappiness: null },
  ];
  state.sortKey = 'playingTimeHappiness';
  state.sortDir = -1;
  assert.deepEqual(apply(rows, {}), [2, 1, 3, 4]);
  state.sortDir = 1;
  assert.deepEqual(apply(rows, {}), [3, 1, 2, 4]);
  state.sortKey = 'ca';
  state.sortDir = -1;
});

function player(id, { posArr = [], posProficiency, age = 20 } = {}) {
  return { id, name: `Player ${id}`, age, posArr, posProficiency };
}

test('transfer and loan checkboxes match either interested result and exclude unread players', () => {
  const rows = [1, 2, 3, 4].map(id => player(id));
  state.interestTrials.set(1, { transfer: 'Passed 10000', loan: 'Passed 5000' });
  state.interestTrials.set(2, { transfer: 'Passed 5000', loan: 'Passed 10000' });
  state.interestTrials.set(3, { transfer: 'Passed 5000', loan: 'Unavailable' });
  try {
    assert.deepEqual(apply(rows, { interestInTransfer: true }), [1]);
    assert.deepEqual(apply(rows, { interestInLoan: true }), [2]);
    assert.deepEqual(apply(rows, { interestInLoan: true, interestInTransfer: true }).sort(), [1, 2]);
    assert.equal(apply(rows, {}).length, 4);
  } finally {
    state.interestTrials.clear();
  }
});

function apply(players, filters) {
  state.mode = 'players';
  state.players = players;
  Object.assign(state.filters, {
    interestInTransfer: false,
    interestInLoan: false,
    pos: [],
    posMinProf: 15,
    ageMin: 0,
    ageMax: 99,
    heightMin: 0,
    heightMax: 999,
    foot: '',
    caMin: 0,
    caMax: 999,
    paMin: 0,
    paMax: 999,
    metaMin: null,
    metaMax: null,
    metaPaMin: null,
    metaPaMax: null,
    valueMin: null,
    valueMax: null,
    feeMin: null,
    feeMax: null,
    wageMin: null,
    wageMax: null,
    gender: '',
    euOnly: false,
    ukIrelandOnly: false,
    overseasOnly: false,
    myClubOnly: false,
    shortlistOnly: false,
    freeOnly: false,
    listedOnly: false,
    loanStatus: '',
    setForReleaseOnly: false,
    notForSaleOnly: false,
    transferStatus: '',
    contract: '',
    contractExpiry: '',
    contractTypes: [],
    advF: [],
    ...filters,
  });
  applyFilters();
  return state.filtered.map((p) => p.id);
}

test('Non-contract ignores removed checkbox values and wages', () => {
  const types = ['amateur', 'month-to-month', 'non-contract', 'youth'];
  const rows = types.map((contractType, index) => ({ ...player(index + 1), contractType }));
  rows.push({ ...player(5), id: 5, wage: 0 }, { ...player(6), id: 6, wage: 1000 });
  assert.equal(apply(rows, {}).length, 6);
  const removed = ['full-time', 'part-time', 'amateur', 'youth', 'month-to-month'];
  assert.equal(apply(rows, { contractTypes: removed }).length, 6);
  assert.deepEqual(contractTypesDraft({ contractTypes: types }), ['non-contract']);
  assert.deepEqual(apply(rows, { contractTypes: types }), [3]);
  assert.deepEqual(apply(rows, { contractTypes: ['non-contract'], ageMin: 21 }), []);
});

test('contract expiry separates expired dates from upcoming windows and missing dates', () => {
  const oldMeta = state.meta;
  const oldYear = state.refYear;
  try {
    state.meta = { ...oldMeta, gameDate: '2026-07-01' };
    state.refYear = 2026;
    const rows = [
      { ...player(1), expires: '2026-06-30' },
      { ...player(2), expires: '2026-07-15' },
      { ...player(3), expires: '2026-09-01' },
      { ...player(4), expires: '2026-12-01' },
      { ...player(5), expires: '2027-05-01' },
      { ...player(6), expires: '' },
      { ...player(7), expires: 'invalid' },
    ];
    assert.deepEqual(apply(rows, { contractExpiry: 'expired' }), [1]);
    const typedRows = rows.map(row => ({ ...row, contractType: row.id === 2 ? 'non-contract' : null }));
    assert.deepEqual(apply(typedRows, { contractTypes: ['expired'] }), [1]);
    assert.deepEqual(apply(typedRows, { contractTypes: ['expired', 'non-contract'] }), [1, 2]);
    assert.deepEqual(apply(typedRows, { contractTypes: ['expired', 'non-contract'], contractExpiry: 'exp6' }), [2]);
    assert.deepEqual(apply(rows, { contractExpiry: 'exp1' }), [2]);
    assert.deepEqual(apply(rows, { contractExpiry: 'exp3' }), [2, 3]);
    assert.deepEqual(apply(rows, { contractExpiry: 'exp6' }), [2, 3, 4]);
    assert.deepEqual(apply(rows, { contractExpiry: 'exp12' }), [2, 3, 4, 5]);
    assert.deepEqual(apply(rows, { contract: 'exp6' }), [2, 3, 4]);
    assert.equal(apply(rows, {}).length, 7);
  } finally {
    state.meta = oldMeta;
    state.refYear = oldYear;
  }
});

test('UK and Ireland and overseas territories combine by union across nationalities', () => {
  const rows = [{ natId: 765 }, { nat: ['Republic of Ireland'] }, { natIds: [390, 214394] },
    { nat: ['Turks & Caicos Islands'] }, { natId: 129523 }, {}].map((data, id) => ({ ...player(id + 1), ...data }));
  assert.deepEqual(apply(rows, { ukIrelandOnly: true }), [1, 2]);
  assert.deepEqual(apply(rows, { overseasOnly: true }), [3, 4]);
  assert.deepEqual(apply(rows, { ukIrelandOnly: true, overseasOnly: true }), [1, 2, 3, 4]);
});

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

test('loan status filters players by current and parent clubs', () => {
  const players = [
    { id: 1, name: 'Loaned', club: 'Borrowing FC', ownerClub: 'Parent FC' },
    { id: 2, name: 'Not loaned', club: 'Parent FC', ownerClub: 'Parent FC' },
    { id: 3, name: 'Same club spelling', club: 'Parent FC', ownerClub: 'parent fc' },
    { id: 4, name: 'No parent club', club: 'Free FC' },
  ];

  assert.deepEqual(apply(players, { loanStatus: 'loan' }), [1]);
  assert.deepEqual(apply(players, { loanStatus: 'notLoan' }), [2, 3, 4]);
});

test('advanced attribute ranges include player personality fields', () => {
  const players = [
    { id: 1, name: 'Low ambition', attrs: { AerialReach: 14 }, ambition: 10 },
    { id: 2, name: 'High ambition', attrs: { AerialReach: 17 }, ambition: 18 },
  ];

  assert.deepEqual(apply(players, {
    advF: [
      { k: 'AerialReach', min: 15, max: 20 },
      { k: 'Ambition', min: 15, max: 20 },
    ],
  }), [2]);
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

test('minimum proficiency truncates like parseInt', () => {
  const players = [
    player(1, { posArr: ['DC'], posProficiency: { DC: 15 } }),
    player(2, { posArr: ['DC'], posProficiency: { DC: 16 } }),
  ];

  assert.deepEqual(apply(players, { pos: ['DC'], posMinProf: '15.9' }), [1, 2]);
});

test('advanced physical, financial and attribute filters narrow player results', () => {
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

  assert.deepEqual(apply(players, { heightMin: 190, heightMax: 210, foot: 'right' }), [2]);
  assert.deepEqual(apply(players, { valueMax: 2_000_000, feeMax: 1_000_000, wageMax: 2_000 }), [1]);
  assert.deepEqual(apply(players, { advF: [{ k: 'acceleration', min: 19, max: null }] }), [2]);
});

test('gender preference filters results unless a specific filter is chosen', () => {
  const players = [player(1), { ...player(2), gender: 1 }];
  state.genderPreference = 'men';
  assert.deepEqual(apply(players, {}), [1]);
  state.genderPreference = 'women';
  assert.deepEqual(apply(players, {}), [2]);
  state.genderPreference = 'both';
  assert.deepEqual(apply(players, { gender: 'v' }), [2]);
});

test('position proficiency can include positions omitted from the display list', () => {
  const players = [
    player(1, { posArr: ['DC'], posProficiency: { DC: 20, ST: 18 } }),
    player(2, { posArr: ['DC'], posProficiency: { DC: 20, ST: 14 } }),
  ];

  assert.deepEqual(apply(players, { pos: ['ST'], posMinProf: 15 }), [1]);
});

test('Meta and PA Meta distinguish blank bounds from zero', () => {
  const rows = [-3, -1, 0, 2].map((meta, i) => ({ ...player(i + 1), _domain: { meta, metaPa: meta } }));
  for (const key of ['meta', 'metaPa']) {
    assert.deepEqual(apply(rows, { [key + 'Max']: -1 }), [1, 2]);
    assert.deepEqual(apply(rows, { [key + 'Min']: 0 }), [3, 4]);
    assert.deepEqual(apply(rows, { [key + 'Min']: -1, [key + 'Max']: 0 }), [2, 3]);
  }
});

test('meta range follows the selected show-meta position, not the best position', () => {
  const attrs = Object.fromEntries(Object.keys(models.ATTR_LABEL).map((key) => [key, 12]));
  attrs.JumpingReach = 18;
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

test('staff free agent filter excludes employed staff', () => {
  state.mode = 'staff';
  state.staff = [
    { id: 207, name: 'Free coach', prefJob: [2], _domain: { free: true } },
    { id: 208, name: 'Employed coach', club: 'Arsenal', prefJob: [2], _domain: { free: false } },
  ];
  Object.assign(state.filters, {
    search: '', ageMin: 0, ageMax: 99, caMin: 0, caMax: 999, paMin: 0, paMax: 999,
    staffRole: '', recruitableOnly: false, shortlistOnly: false, pos: [], heightMin: 0, heightMax: 999,
    foot: '', contract: 'free', contractExpiry: '', contractTypes: [], advF: [],
  });
  applyFilters();
  assert.deepEqual(state.filtered.map((p) => p.id), [207]);
  state.filters.contract = '';
  applyFilters();
  assert.deepEqual(state.filtered.map((p) => p.id), [207, 208]);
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

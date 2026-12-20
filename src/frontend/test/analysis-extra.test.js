// Extra analysis / Best XI coverage: cheap invariants that analysis.test.js does
// not already assert. Same TypeScript resolve hook and window stub.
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

const { state } = await import('../src/stores/state.ts');
const xi = await import('../src/lib/bestxi.ts');
const an = await import('../src/lib/analysis.ts');

const resetState = () => {
  state.players = [];
  state.metaViewPos = null;
  state.meta = {};
  state.refYear = 2027;
  state.refDoy = 183;
};

const hasAttrs = () => ({ attrs: {} });

test('players missing attrs, positions and proficiency do not crash grouping', () => {
  resetState();
  const players = [
    { id: 1, name: 'Only id and name' },
    { id: 2, name: 'Empty arrays', posArr: [], posProficiency: {} },
  ];
  assert.doesNotThrow(() => {
    an.playersByExactPosition(players, ['GK', 'ST'], 15, new Set(['first']));
    an.indexPlayersByClub(players, new Set(['first']));
    an.metricStats(players, (p) => p.ca ?? null);
  });

  const groups = an.playersByExactPosition(players, ['GK', 'ST'], 15, new Set(['first']));
  assert.equal(groups.get('GK').length, 0);
  assert.equal(groups.get('ST').length, 0);
  assert.equal(an.metricStats(players, (p) => p.ca ?? null), null);
});

test('null-field players do not crash the lineup or remaining lists', () => {
  resetState();
  const players = [{ id: 1, name: 'Sparse' }, { id: 2, name: 'No attrs', posArr: ['ST'] }];
  const scores = xi.indexPositionScores(players);
  assert.equal(scores.size, 2);

  const formation = xi.XI_FORMATIONS['4-3-3 DM Wide'];
  assert.doesNotThrow(() => xi.findOptimalLineup(players, formation, scores, 15));
  const result = xi.findOptimalLineup(players, formation, scores, 15);
  assert.equal(result.filled, 0);
  assert.equal(result.average, null);

  assert.doesNotThrow(() => xi.remainingByPosition(players, scores, 15));
  // A sparse player who lists ST still appears, but with a null score instead of crashing.
  const remaining = xi.remainingByPosition(players, scores, 15);
  const st = remaining.find((group) => group.pos === 'ST');
  assert.ok(st);
  assert.equal(st.rows[0].score, null);
});

test('positionSlots returns unique codes in POS_ORDER order', () => {
  resetState();
  const formation = xi.XI_FORMATIONS['4-4-2 Diamond Narrow'];
  const slots = an.positionSlots(formation);
  assert.deepEqual([...new Set(slots)], slots);
  const indices = slots.map((pos) => xi.POS_ORDER.indexOf(pos));
  assert.deepEqual([...indices].sort((a, b) => a - b), indices);
  assert.ok(slots.includes('GK') && slots.includes('ST') && slots.includes('AMC'));
});

test('every selectable formation fills eleven slots and exposes unique keys', () => {
  resetState();
  assert.equal(xi.XI_SELECTABLE_KEYS.length, Object.keys(xi.XI_FORMATIONS).length);
  assert.equal(new Set(xi.XI_SELECTABLE_KEYS).size, xi.XI_SELECTABLE_KEYS.length);
  for (const key of xi.XI_SELECTABLE_KEYS) {
    assert.equal(xi.XI_FORMATIONS[key].length, 11, `${key} must have 11 slots`);
  }
});

test('selectableTeamGroups falls back to first and drops unknown groups', () => {
  resetState();
  assert.deepEqual([...xi.selectedTeamGroups(undefined)], ['first']);
  assert.deepEqual([...xi.selectedTeamGroups('nope')], ['first']);
  assert.deepEqual([...xi.selectedTeamGroups(['youth', 'bogus', 'res'])], ['youth', 'res']);
});

test('matchesTeamFilter reads the player team type through teamGroup', () => {
  resetState();
  assert.equal(xi.matchesTeamFilter({ id: 1, teamType: 0 }, new Set(['first'])), true);
  assert.equal(xi.matchesTeamFilter({ id: 1, teamType: 1 }, new Set(['first'])), false);
  assert.equal(xi.matchesTeamFilter({ id: 1, teamType: 10 }, new Set(['res'])), true);
  assert.equal(xi.matchesTeamFilter({ id: 1, teamType: 12 }, new Set(['youth'])), true);
  assert.equal(xi.matchesTeamFilter({ id: 1, teamType: 11 }, new Set(['youth'])), true);
  assert.equal(xi.matchesTeamFilter({ id: 1, teamType: 10, isYouth: true }, new Set(['youth'])), false);
  assert.equal(xi.matchesTeamFilter({ id: 1 }, new Set(['first'])), false);
});

test('club nation uses the explicit country qualifier in the division', () => {
  resetState();
  const clubs = [
    { id: 1, name: 'Town FC', div: 'Premier League - Spain' },
    { id: 2, name: 'Town United', nation: 'England', div: 'Premier League' },
  ];
  assert.equal(an.clubColumns().find((column) => column.key === 'nation').get(clubs[0]), 'Spain');
  assert.deepEqual(an.filterClubs(clubs, { nation: 'england' }).map((club) => club.id), [2]);
});

test('slotFmPositions narrows by side so AML and AMC never share a code', () => {
  resetState();
  const leftWing = { role: 'wing', line: 'am', side: 'L', t: 30, l: 15 };
  const rightWing = { role: 'wing', line: 'am', side: 'R', t: 30, l: 85 };
  const centreAm = { role: 'am', line: 'am', side: 'C', t: 30, l: 50 };
  assert.deepEqual(xi.slotFmPositions(leftWing), ['AML']);
  assert.deepEqual(xi.slotFmPositions(rightWing), ['AMR']);
  assert.deepEqual(xi.slotFmPositions(centreAm), ['AMC']);
});

test('metricStats ignores non-finite values and returns min/average/max', () => {
  resetState();
  const players = [{ id: 1, ca: 10 }, { id: 2, ca: 20 }, { id: 3, ca: null }, { id: 4, ca: NaN }];
  const stats = an.metricStats(players, (p) => p.ca);
  assert.deepEqual(stats, { min: 10, average: 15, max: 20 });
});

test('sortPlayers puts null values last and keeps ties stable', () => {
  resetState();
  // The view wraps each metric as a column so columnValue can call its getter.
  const columns = an.metricColumns('ST', false, true).map((metric) => ({ ...metric, metric }));
  const players = [
    { id: 1, name: 'A', ca: 10 },
    { id: 2, name: 'B', ca: 20 },
    { id: 3, name: 'C', ca: null },
    { id: 4, name: 'D', ca: 20 },
  ];
  const sorted = an.sortPlayers(players, columns, 'ca', -1, 'ST');
  assert.deepEqual(sorted.map((p) => p.id), [2, 4, 1, 3]);
});

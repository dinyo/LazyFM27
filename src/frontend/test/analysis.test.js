// Pure analysis / Best XI tests. Run with `node --test test/analysis.test.js`.
// The renderer modules are TypeScript with extensionless relative imports; a
// tiny resolve hook maps those to .ts and a window stub satisfies the store
// import chain. No fixture needs a dump or a DOM.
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

const xi = await import('../src/lib/bestxi.ts');
test('playing time XI prioritizes unhappy eligible players and breaks ties by Meta', () => {
  const squad = [-30, '-30', -20, -90, null].map((playingTimeHappiness, id) => ({
    id, playingTimeHappiness, posProficiency: { GK: id === 3 ? 10 : 20 },
  }));
  const scores = new Map(squad.map(p => [p, new Map([['GK', p.id * 10]])]));
  const slot = { role: 'gk', line: 'gk', side: 'C', t: 90, l: 50 };
  const result = xi.playingTimeXI(squad, [slot], scores, 15);
  assert.equal(result.lineup[0].player.id, 1);
  assert.equal(result.average, -30);
  assert.equal(xi.playingTimeXI([squad[4]], [slot], scores, 15).filled, 0);
});
const an = await import('../src/lib/analysis.ts');

test('on-demand club squads use current club IDs and exclude other clubs and outgoing loans', () => {
  const players = [
    { id: 1, clubId: 10, club: 'Alpha' },
    { id: 2, clubId: 20, club: 'Beta', ownerClubId: 10, ownerClub: 'Alpha' },
    { id: 3, clubId: 10, club: 'Alpha', ownerClubId: 20, ownerClub: 'Beta' },
  ];
  const index = an.indexPlayersByClub(players);
  assert.deepEqual(an.squadForClub({ id: 10, name: 'Alpha' }, index).map(p => p.id), [1, 3]);
  assert.deepEqual(an.squadForClub({ name: 'Alpha' }, index).map(p => p.id), [1, 3]);
  assert.deepEqual(an.squadForClub({ id: 30, name: 'Empty' }, index), []);
  assert.equal(an.metricStats([], () => null), null);
  assert.equal(an.calculateClubBestXi({ id: 30, name: 'Empty' }, index)?.average ?? null, null);
});

const player = (id, positions, proficiency, teamType = 0) => ({
  id, name: `Player ${id}`, posArr: positions, posProficiency: proficiency,
  teamType, attrs: { Finishing: 12 },
});

const indexOf = (...entries) =>
  new Map(entries.map(([p, scores]) => [p, new Map(Object.entries(scores))]));

test('squad XI positions exclude starters from backups and leave excess players unassigned', async () => {
  const { squadLineupPositions } = await import('../src/lib/squad-lineups.ts');
  const players = [1, 2, 3].map((id) => ({
    ...player(id, ['ST'], { ST: 20 }), injured: true,
  }));
  const formation = [{ role: 'af', line: 'fw', side: 'C', t: 15, l: 50 }];
  const { primary, backup } = squadLineupPositions(players, formation, 15);
  assert.equal(primary.size, 1);
  assert.equal(backup.size, 1);
  assert.equal([...primary.values()][0], 'ST');
  assert.equal([...backup.values()][0], 'ST');
  assert.ok([...primary.keys()].every((id) => !backup.has(id)));
  assert.equal(players.filter((p) => !primary.has(String(p.id)) && !backup.has(String(p.id))).length, 1);
});

test('Hungarian solver picks a minimum-cost assignment', () => {
  const assignment = xi.solveMinCostAssignment([
    [4, 1, 3],
    [2, 0, 5],
  ]);
  assert.deepEqual(assignment, [1, 0]);
});

test('lineup fills every possible slot before chasing a higher score', () => {
  const left = player(1, ['DL'], { DL: 15 });
  const right = player(2, ['DR'], { DR: 15 });
  const formation = [
    { role: 'fb', line: 'df', side: 'L', t: 75, l: 15 },
    { role: 'fb', line: 'df', side: 'R', t: 75, l: 85 },
  ];
  const scores = indexOf([left, { DL: 9 }], [right, { DR: 4 }]);
  const result = xi.findOptimalLineup([left, right], formation, scores, 15);

  assert.deepEqual(result.lineup.map((slot) => slot.player?.id), [1, 2]);
  assert.equal(result.filled, 2);
});

test('proficiency floor excludes a player from a slot they cannot play well', () => {
  const below = player(1, ['DL'], { DL: 14 });
  const slot = { role: 'fb', line: 'df', side: 'L', t: 75, l: 15 };
  const scores = indexOf([below, { DL: 20 }]);

  assert.equal(xi.bestForSlot(below, slot, scores.get(below), xi.slotFmPositions(slot), 15), null);
});

test('auto formation chooses the option with the most filled positions', () => {
  const squad = [
    player(1, ['GK'], { GK: 20 }),
    player(2, ['DC'], { DC: 20 }),
    player(3, ['DC'], { DC: 20 }),
  ];
  const scores = new Map(squad.map((p) => [p, new Map([[p.posArr[0], 10]])]));
  const best = xi.autoDetectBestFormation(squad, 'meta', 15, scores);

  assert.ok(best.key);
  assert.ok(best.result.lineup.filter((slot) => slot.player).length >= 3);
});

test('exact-position groups respect proficiency and team groups', () => {
  const starter = player(1, ['DL'], { DL: 18 }, 0);
  const reserve = player(2, ['DL'], { DL: 18 }, 1);
  const youth = player(3, ['DL'], { DL: 10 }, 10);
  const positions = ['GK', 'DL'];
  const groups = an.playersByExactPosition([starter, reserve, youth], positions, 15, new Set(['first']));

  assert.deepEqual(groups.get('DL').map((p) => p.id), [1]);
  assert.equal(groups.get('GK').length, 0);
  assert.equal(an.meetsProficiency(youth, 'DL', 15), false);
});

test('position slots are unique and follow the position order', () => {
  const formation = xi.XI_FORMATIONS['4-3-3 DM Wide'];
  const slots = an.positionSlots(formation);

  assert.deepEqual([...new Set(slots)], slots);
  assert.ok(slots.includes('GK') && slots.includes('AMR') && slots.includes('ST'));
});

test('club filters and sorting work on plain objects', () => {
  const clubs = [
    { id: 1, name: 'Arsenal', nation: 'England', div: 'Premier League', reputation: 8000 },
    { id: 2, name: 'Ajax', nation: 'Netherlands', div: 'Eredivisie', reputation: 6500 },
  ];
  const columns = an.clubColumns(() => 0, () => null);
  const filtered = an.filterClubs(clubs, { nation: 'England' });
  const partialDivision = an.filterClubs(clubs, { division: 'premier' });
  const sorted = an.sortClubs(clubs, 'reputation', -1, columns);

  assert.deepEqual(filtered.map((club) => club.name), ['Arsenal']);
  assert.deepEqual(partialDivision.map((club) => club.name), ['Arsenal']);
  assert.deepEqual(sorted.map((club) => club.name), ['Arsenal', 'Ajax']);
});

test('club columns expose native finance and facility fields when present', () => {
  const club = {
    name: 'Barcelona',
    balance: 52_654_056,
    transferBudget: 21_475_798,
    wageBudget: 4_843_451,
    wageUsed: 4_851_391,
    trainingFacilities: 19,
    youthTrainingFacilities: 20,
    juniorCoaching: 20,
    youthRecruitment: 20,
    corporateFacilities: 12,
  };
  const columns = an.clubColumns();
  for (const key of [
    'balance', 'transferBudget', 'wageBudget', 'wageUsed',
    'trainingFacilities', 'youthTrainingFacilities', 'juniorCoaching',
    'youthRecruitment', 'corporateFacilities',
  ]) {
    assert.equal(columns.find((column) => column.key === key)?.get(club), club[key]);
  }
});

test('club columns render Go-normalized domain values when available', () => {
  const club = {
    balance: 10,
    wageBudget: 20,
    _domain: {
      financeReady: true,
      columnValues: { balance: 35, wageBudget: 25, wageUsed: 17, trainingFacilities: 18 },
    },
  };
  const columns = an.clubColumns();
  for (const [key, value] of Object.entries({
    balance: 35,
    wageBudget: 25,
    wageUsed: 17,
    trainingFacilities: 18,
  })) {
    assert.equal(columns.find((column) => column.key === key)?.get(club), value);
  }
});

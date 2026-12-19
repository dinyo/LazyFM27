// Data-core tests: the parser is plain JS so these run with `node --test`
// without a TypeScript loader. The worker imports the same module.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createDumpParser, adaptFmfDump, normalizeShortlistIds } from '../src/lib/parse-core.js';
import { passesShortlistFilter } from '../src/lib/filters.js';

const DUMP = {
  meta: { generated: true, gameDate: '2027-06-15', gameYear: 2027, myClub: 'Test FC' },
  players: [
    { id: 1, name: 'One', club: 'Test FC', nat: ['Netherlands'], posArr: ['ST'] },
    { id: 2, name: 'Two', club: 'Other FC', nat: ['Netherlands'], posArr: ['DC'] },
  ],
  staff: [{ id: 9, name: 'Coach', staffAttrs: { Aanvallen: 16 } }],
  clubs: [{ id: 10, name: 'Test FC', nation: 'Netherlands', div: 'Test League' }],
};

function chunks(text, size) {
  const out = [];
  for (let i = 0; i < text.length; i += size) out.push(text.slice(i, i + size));
  return out;
}

test('parser reads meta, players, staff and clubs across awkward chunk boundaries', () => {
  const text = JSON.stringify(DUMP);
  const parser = createDumpParser();
  for (const part of chunks(text, 3)) parser.push(part);
  const data = parser.finish();

  assert.equal(data.complete, true);
  assert.equal(data.meta.gameYear, 2027);
  assert.equal(data.players.length, 2);
  assert.deepEqual(data.players.map((p) => p.id), [1, 2]);
  assert.deepEqual(data.players[0].posArr, ['ST']);
  assert.equal(data.staff.length, 1);
  assert.equal(data.staff[0].staffAttrs.Aanvallen, 16);
  assert.equal(data.clubs.length, 1);
  assert.equal(data.clubs[0].name, 'Test FC');
});

test('parser accepts a single chunk and an empty final flush', () => {
  const parser = createDumpParser();
  parser.push(JSON.stringify(DUMP));
  parser.push('');
  const data = parser.finish();
  assert.equal(data.complete, true);
  assert.equal(data.players.length, 2);
});

test('parser rejects a truncated dump', () => {
  const parser = createDumpParser();
  const text = JSON.stringify(DUMP);
  for (const part of chunks(text.slice(0, -12), 7)) parser.push(part);
  assert.equal(parser.finish().complete, false);
});

test('parser rejects a truncated value inside a string', () => {
  const parser = createDumpParser();
  parser.push('{"meta":{"generated":true,"title":"cut off');
  assert.equal(parser.finish().complete, false);
});

test('parser surfaces malformed element JSON', () => {
  const parser = createDumpParser();
  assert.throws(
    () => parser.push('{"meta":{"bad": }}'),
    /JSON|Unexpected|position/i,
  );
});

test('adapter synthesizes a numeric club catalog for reader dumps', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true, myClub: 'Test FC' },
    players: [
      { id: 1, club: 'Test FC', clubRep: 5000 },
      { id: 2, club: 'Other FC', ownerClub: 'Test FC' },
    ],
    staff: [{ id: 9 }],
  });
  assert.equal(adapted.clubs.length, 2);
  assert.equal(adapted.meta.myClubId, 1);
  assert.equal(adapted.players[0].clubId, 1);
  assert.equal(adapted.players[1].ownerClubId, 1);
  assert.equal(adapted.players[0].playingTimeHappiness, null);
  assert.equal(adapted.clubs[0].trainingFacilities, null);
});

test('adapter rebuilds a missing club catalog from an already marked dump', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true, playerValueSource: 'fm27-guide-value-234', myClub: 'Test FC' },
    players: [{ id: 1, club: 'Test FC', clubRep: 5000 }],
    staff: [],
    clubs: [],
  });

  assert.equal(adapted.clubs.length, 1);
  assert.equal(adapted.clubs[0].name, 'Test FC');
  assert.equal(adapted.players[0].clubId, 1);
  assert.equal(adapted.meta.myClubId, 1);
});

test('adapter leaves an already adapted dump untouched', () => {
  const raw = {
    meta: { generated: true, playerValueSource: 'fm27-guide-value-234' },
    players: [],
    staff: [],
    clubs: [{ id: 3, name: 'Known' }],
  };
  assert.equal(adaptFmfDump(raw), raw);
});

test('adapter normalizes reader-shaped posNat, prefJob, jobPrefs and askingPrice', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true, myClub: 'Test FC' },
    players: [
      {
        id: 1,
        club: 'Test FC',
        posArr: ['GK', 'DC', 'ST'],
        posNat: [18, 0, 14],
        listed: true,
        askingPrice: 2500000,
      },
    ],
    staff: [
      {
        id: 9,
        job: 'Coach',
      prefJob: [2],
        jobPrefs: [4, 0, 17, 0, 6, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0],
      },
    ],
  });
  const player = adapted.players[0];
  // posNat aligns with posArr; zeros are skipped.
  assert.deepEqual(player.posProficiency, { GK: 18, ST: 14 });
  assert.equal(player.fee, 2500000);
  const coach = adapted.staff[0];
  assert.deepEqual(coach.preferredJobFamily, [2]);
  assert.equal(coach.preferredJobId, null);
  assert.deepEqual(coach.jobInterests, {
    Manager: 4,
    Coach: 17,
    Scout: 6,
  });
});

test('adapter only treats a listed player askingPrice as a fee', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true },
    players: [
      { id: 1, listed: false, askingPrice: 2500000 },
      { id: 2, listed: true, askingPrice: 3000000 },
    ],
    staff: [],
  });
  assert.equal(adapted.players[0].fee, undefined);
  assert.equal(adapted.players[1].fee, 3000000);
});

test('adapter preserves unchanged records when normalizing only a few rows', () => {
  const unchangedPlayer = { id: 1, listed: false, askingPrice: 2500000 };
  const listedPlayer = { id: 2, listed: true, askingPrice: 3000000 };
  const unchangedStaff = { id: 3, job: 'Coach' };
  const normalizedStaff = { id: 4, prefJob: [2] };
  const adapted = adaptFmfDump({
    meta: { generated: true },
    players: [unchangedPlayer, listedPlayer],
    staff: [unchangedStaff, normalizedStaff],
    clubs: [{ id: 1, name: 'Test FC' }],
  });

  assert.strictEqual(adapted.players[0], unchangedPlayer);
  assert.notStrictEqual(adapted.players[1], listedPlayer);
  assert.strictEqual(adapted.staff[0], unchangedStaff);
  assert.notStrictEqual(adapted.staff[1], normalizedStaff);
});

test('adapter never overwrites fields that already exist', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true, playerValueSource: 'fm27-guide-value-234' },
    players: [
      {
        id: 1,
        club: 'Test FC',
        posArr: ['GK', 'ST'],
        posNat: [18, 14],
        posProficiency: { ST: 20 },
        askingPrice: 2500000,
        fee: 100,
      },
    ],
    staff: [
      {
        id: 9,
        prefJob: [2],
        preferredJobId: 20,
        jobPrefs: [4, 0, 17],
        jobInterests: { Coach: 19 },
      },
    ],
    clubs: [{ id: 3, name: 'Test FC' }],
  });
  assert.deepEqual(adapted.players[0].posProficiency, { ST: 20 });
  assert.equal(adapted.players[0].fee, 100);
  assert.equal(adapted.staff[0].preferredJobId, 20);
  assert.deepEqual(adapted.staff[0].preferredJobFamily, [2]);
  assert.deepEqual(adapted.staff[0].jobInterests, { Coach: 19 });
  // Unchanged records keep identity too.
  assert.equal(adapted.players[0].posArr[0], 'GK');
});

test('adapter leaves posProficiency undefined when both posNat and posArr are absent', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true },
    players: [{ id: 1, club: 'Test FC' }],
    staff: [],
  });
  assert.equal('posProficiency' in adapted.players[0], false);
});

test('shortlist IDs are normalized to safe positive integers', () => {
  const ids = normalizeShortlistIds([1, '2', 0, -3, 1.5, 0xffffffff, 0x100000000]);
  assert.deepEqual([...ids], [1, 2, 0xffffffff]);
});

test('shortlist-only filter keeps just shortlisted rows', () => {
  const shortlist = new Set([2]);
  assert.equal(passesShortlistFilter(false, shortlist, 1), true);
  assert.equal(passesShortlistFilter(true, shortlist, 1), false);
  assert.equal(passesShortlistFilter(true, shortlist, 2), true);
  assert.equal(passesShortlistFilter(true, shortlist, '2'), true);
});

// Reader-shaped dump adapter tolerance. This exercises the plain-JS adapter with
// deliberately sparse records: the reader is allowed to omit nearly everything,
// and the app must not throw for it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { adaptFmfDump } from '../src/lib/parse-core.js';

test('adapter tolerates players with only id and name', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true },
    players: [{ id: 1, name: 'Bare' }],
    staff: [],
  });

  const player = adapted.players[0];
  assert.equal(player.id, 1);
  assert.equal(player.name, 'Bare');
  assert.equal(player.clubId, null);
  assert.equal(player.ownerClubId, null);
  assert.equal(player.divisionId, null);
  assert.equal(player.nationalTeamId, null);
  assert.equal(player.playingTimeHappiness, null);
  assert.equal('posProficiency' in player, false);
  assert.equal('fee' in player, false);
  assert.deepEqual(adapted.clubs, []);
  assert.equal(adapted.meta.myClubId, null);
});

test('adapter preserves playing-time happiness values when it rebuilds clubs', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true },
    players: [{
      id: 1,
      club: 'Test FC',
      playingTimeHappiness: 'Content',
      playingTimeHappinessStatus: 'Happy with playing time',
      playingTimeHappinessSource: 'bepinex-ui-channel',
    }],
    staff: [],
  });

  assert.equal(adapted.players[0].playingTimeHappiness, 'Content');
  assert.equal(adapted.players[0].playingTimeHappinessStatus, 'Happy with playing time');
  assert.equal(adapted.players[0].playingTimeHappinessSource, 'bepinex-ui-channel');
});

test('adapter tolerates staff with no attributes and no job fields', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true },
    players: [],
    staff: [{ id: 9, name: 'Anonymous Coach' }],
  });

  const staff = adapted.staff[0];
  assert.equal(staff.id, 9);
  assert.equal(staff.name, 'Anonymous Coach');
  assert.equal(staff.preferredJobId, null);
  assert.equal(staff.preferredJobFamily, null);
  assert.equal(staff.jobInterests, null);
  assert.equal(staff.nationalTeamId, null);
  assert.equal('staffAttrs' in staff, false);
});

test('adapter tolerates empty players, staff and clubs arrays', () => {
  const adapted = adaptFmfDump({ meta: { generated: true }, players: [], staff: [], clubs: [] });
  assert.deepEqual(adapted.players, []);
  assert.deepEqual(adapted.staff, []);
  assert.deepEqual(adapted.clubs, []);
  assert.equal(adapted.meta.myClubId, null);
});

test('adapter tolerates missing players, staff and clubs keys entirely', () => {
  const adapted = adaptFmfDump({ meta: { generated: true } });
  assert.deepEqual(adapted.players, []);
  assert.deepEqual(adapted.staff, []);
  assert.deepEqual(adapted.clubs, []);
});

test('adapter returns null or non-object input untouched', () => {
  assert.equal(adaptFmfDump(null), null);
  assert.equal(adaptFmfDump(undefined), undefined);
  const noMeta = { players: [] };
  assert.equal(adaptFmfDump(noMeta), noMeta);
});

test('adapter keeps partially filled reader records without inventing values', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true },
    players: [
      { id: 1, name: 'A', posArr: ['ST'] },
      { id: 2, name: 'B', posArr: ['DC'], posNat: [] },
      { id: 3, name: 'C', posArr: ['GK'], posNat: [17] },
      { id: 4, name: 'D', askingPrice: 0 },
    ],
    staff: [{ id: 9, job: 'Coach' }],
  });

  assert.equal('posProficiency' in adapted.players[0], false);
  // Empty posNat matches an empty proficiency map, but posArr is preserved.
  assert.deepEqual(adapted.players[1].posProficiency, {});
  assert.deepEqual(adapted.players[2].posProficiency, { GK: 17 });
  assert.equal('fee' in adapted.players[3], false);
  assert.equal(adapted.staff[0].preferredJobId, null);
  assert.equal(adapted.staff[0].preferredJobFamily, null);
  assert.equal(adapted.staff[0].jobInterests, null);
});

test('adapter does not treat reader position names as proficiency values', () => {
  const adapted = adaptFmfDump({
    meta: { generated: true },
    players: [{
      id: 1,
      posArr: ['AMC', 'ST'],
      posNat: ['AMC'],
    }],
    staff: [],
  });

  assert.equal('posProficiency' in adapted.players[0], false);
});

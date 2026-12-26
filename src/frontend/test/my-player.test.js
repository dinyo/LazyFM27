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

const { myClubPlayers } = await import('../src/lib/my-player.ts');
const { squadLineupPositions } = await import('../src/lib/squad-lineups.ts');
const { XI_FORMATIONS } = await import('../src/lib/bestxi.ts');

test('reserve team players are included when the reserve team is selected', () => {
  const players = [
    { id: 1, clubId: 10, teamType: 1 },
    { id: 2, clubId: 10, teamType: 0 },
    { id: 3, clubId: 20, teamType: 1 },
  ];

  assert.deepEqual(
    myClubPlayers(players, { myClubId: 10 }, ['res']).map((player) => player.id),
    [1],
  );
});

test('reserves include U21 and exclude U18', () => {
  const players = [
    { id: 1, clubId: 10, teamType: 10 },
    { id: 2, clubId: 10, teamType: 0 },
    { id: 3, clubId: 20, teamType: 10 },
    { id: 4, clubId: 10, teamType: 12 },
    { id: 5, clubId: 20, teamType: 12 },
  ];

  assert.deepEqual(
    myClubPlayers(players, { myClubId: 10 }, ['res']).map((player) => player.id),
    [1],
  );
});

test('U18 and U19 team players are included when youth is selected', () => {
  const players = [
    { id: 1, clubId: 10, teamType: 11 }, // U18
    { id: 2, clubId: 10, teamType: 13 }, // U19/youth
    { id: 3, clubId: 10, teamType: 10 }, // U21
    { id: 4, clubId: 10, teamType: 12 }, // Manchester City U18
    { id: 5, clubId: 10, teamType: 10, isYouth: true }, // explicit youth flag
  ];

  assert.deepEqual(
    myClubPlayers(players, { myClubId: 10 }, ['youth']).map((player) => player.id),
    [1, 2, 4],
  );
});

test('club names match when a usable club ID is unavailable', () => {
  const players = [
    { id: 1, club: '  My Club ', teamType: 0 },
    { id: 2, ownerClub: 'MY CLUB', teamType: 0 },
    { id: 3, club: 'Other Club', teamType: 0 },
  ];

  assert.deepEqual(
    myClubPlayers(players, { myClubId: 0, myClub: 'my club' }, ['first']).map((player) => player.id),
    [1, 2],
  );
});

test('players loaned out remain included in their owner club squad', () => {
  const players = [
    { id: 1, clubId: 20, ownerClubId: 10, teamType: 0 },
    { id: 2, clubId: 20, ownerClubId: 30, teamType: 0 },
  ];

  assert.deepEqual(
    myClubPlayers(players, { myClubId: 10 }, ['first']).map((player) => player.id),
    [1],
  );
});

test('loaned players use the owner squad group instead of the borrowing club group', () => {
  const players = [{ id: 1, club: 'Chelsea', ownerClub: 'City', teamType: 0, ownerTeamType: 11 }];
  assert.deepEqual(myClubPlayers(players, { myClub: 'City' }, ['youth']).map(p => p.id), [1]);
  assert.deepEqual(myClubPlayers(players, { myClub: 'City' }, ['first']), []);
});

test('lineup positions exclude loaned players from Best and Backup XI', () => {
  const players = [
    { id: 1, name: 'Loanee', club: 'Town FC', ownerClub: 'Parent FC', attrs: { Finishing: 20 },
      posArr: ['ST'], posProficiency: { ST: 20 }, _domain: { metaByPosition: { ST: 20 } } },
    { id: 2, name: 'Own striker', club: 'Town FC', ownerClub: 'Town FC', attrs: { Finishing: 15 },
      posArr: ['ST'], posProficiency: { ST: 20 }, _domain: { metaByPosition: { ST: 15 } } },
  ];
  const result = squadLineupPositions(players, XI_FORMATIONS['4-2-4'], 15);
  assert.equal(result.primary.has('1'), false);
  assert.equal(result.backup.has('1'), false);
  assert.equal(result.primary.get('2'), 'ST');
});

test('same-name mens and womens squads remain separate', () => {
  const players = [
    { id: 1, club: 'City', teamType: 0 },
    { id: 2, club: 'City', teamType: 0, gender: 1 },
    { id: 3, club: 'Other', ownerClub: 'City', teamType: 0 },
  ];
  assert.deepEqual(myClubPlayers(players, { myClub: 'City', myClubGender: 0 }, ['first']).map(p => p.id), [1, 3]);
  assert.deepEqual(myClubPlayers(players, { myClub: 'City', myClubGender: 1 }, ['first']).map(p => p.id), [2]);
  assert.deepEqual(myClubPlayers(players, { myClubId: 10, myClub: 'City', myClubGender: 0 }, ['first'], 1).map(p => p.id), [2]);
});

test('unknown team groups never match selected teams while valid and own-club filters remain', () => {
  const players = [
    { id: 1, clubId: 10, teamType: 0 },
    { id: 2, clubId: 10, teamType: null },
    { id: 3, clubId: 10 },
    { id: 4, clubId: 10, teamType: 99 },
    { id: 5, clubId: 20, teamType: 0 },
  ];

  assert.deepEqual(
    myClubPlayers(players, { myClubId: 10 }, ['first']).map((player) => player.id),
    [1],
  );
  assert.deepEqual(
    myClubPlayers(players, { myClubId: 10 }, ['first', 'res', 'youth']).map((player) => player.id),
    [1, 4],
  );
});

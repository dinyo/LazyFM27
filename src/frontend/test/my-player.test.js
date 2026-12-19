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

test('youth team players are included when the youth team is selected', () => {
  const players = [
    { id: 1, clubId: 10, teamType: 10 },
    { id: 2, clubId: 10, teamType: 0 },
    { id: 3, clubId: 20, teamType: 10 },
  ];

  assert.deepEqual(
    myClubPlayers(players, { myClubId: 10 }, ['youth']).map((player) => player.id),
    [1],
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

test('owner club ID matches players loaned out by the manager club', () => {
  const players = [
    { id: 1, clubId: 20, ownerClubId: 10, teamType: 0 },
    { id: 2, clubId: 20, ownerClubId: 30, teamType: 0 },
  ];

  assert.deepEqual(
    myClubPlayers(players, { myClubId: 10 }, ['first']).map((player) => player.id),
    [1],
  );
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

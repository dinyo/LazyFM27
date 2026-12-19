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
const { metricValueColorClass } = await import('../src/lib/rankings.ts');

function globalPlayers() {
  return Array.from({ length: 100 }, (_, index) => ({
    id: index + 1,
    ca: 100 - index,
  }));
}

test('percentile classes use the complete player population, not filtered rows', () => {
  const players = globalPlayers();
  state.allPlayers = players;
  state.players = [players[0], players[99]];

  assert.equal(metricValueColorClass('ca', 1), 'text-slate-400');
  assert.equal(metricValueColorClass('ca', 100), 'text-emerald-300 font-extrabold');
});

test('percentile classes follow the requested boundaries', () => {
  const players = Array.from({ length: 1000 }, (_, index) => ({
    id: index + 1,
    ca: 1000 - index,
  }));
  state.allPlayers = players;
  state.players = players;

  const boundaries = [
    [1000, 'text-emerald-300 font-extrabold'],
    [999, 'text-emerald-300 font-extrabold'],
    [998, 'text-emerald-400'],
    [996, 'text-green-300'],
    [995, 'text-green-300'],
    [993, 'text-green-400'],
    [992, 'text-green-400'],
    [991, 'text-green-400'],
    [990, 'text-green-500'],
    [980, 'text-green-600'],
    [979, 'text-green-600'],
    [950, 'text-lime-400'],
    [900, 'text-lime-500'],
    [850, 'text-yellow-400'],
    [800, 'text-amber-400'],
    [700, 'text-orange-400'],
    [600, 'text-orange-500'],
    [500, 'text-red-400'],
    [400, 'text-red-500'],
    [300, 'text-slate-400'],
  ];

  for (const [value, expected] of boundaries) {
    assert.equal(metricValueColorClass('ca', value), expected, `CA ${value}`);
  }
});

test('Wails rank colors use compact cutoffs, including ties and intermediate values', async () => {
  state.allPlayers = [{ id: 1, ca: 100 }, { id: 2, ca: 80 }, { id: 3, ca: 60 }];
  state.staff = [];
  window.api.host = 'wails';
  let calls = 0;
  window.api.domainRankValues = async ({ metric, population, bands }) => {
    calls++;
    assert.equal(metric, 'ca');
    assert.equal(population, 'players');
    assert.equal(bands.length, 14);
    return bands.map(limit => [100, 80, 60][Math.ceil(limit * 3 / 100) - 1]);
  };

  assert.equal(metricValueColorClass('ca', 60), '');
  await new Promise((resolve) => setImmediate(resolve));
  assert.equal(calls, 1);
  assert.equal(metricValueColorClass('ca', 60), 'text-red-500');
  assert.equal(metricValueColorClass('ca', 100), 'text-emerald-300 font-extrabold');
  assert.equal(metricValueColorClass('ca', 90), 'text-orange-400');
  assert.equal(metricValueColorClass('ca', 59), 'text-slate-400');
});

// Model tests. Invariants only: bounds, monotonicity, ordering and NaN-safety.
// No exact magic meta numbers are asserted, so tuning a preset does not break
// these tests.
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
const m = await import('../src/lib/models.ts');
const { default: matchLab } = await import('../src/presets/match_lab.ts');

test('best meta position ignores the selected view and handles missing scores', () => {
  freshState();
  state.metaViewPos = 'ST';
  const player = { _domain: { metaByPosition: { ST: 12.10, AMC: 19.22, MC: NaN } } };
  assert.deepEqual(m.bestMetaPosition(player), { pos: 'AMC', score: 19.22 });
  assert.equal(m.metaScore(player), 12.10);
  assert.equal(m.bestMetaPosition({ _domain: {} }), null);
  assert.equal(m.bestMetaPosition({}), null);
  state.metaViewPos = '';
});

test('best meta position uses the highest effective score for local players', () => {
  freshState();
  const player = { posArr: ['ST', 'AMC'], attrs: attrs(12) };
  const best = m.metaScoresByPosition(player, player.attrs)[0];
  assert.deepEqual(m.bestMetaPosition(player), { pos: best.pos, score: best.effectiveMeta });
});

test('best meta position follows minimum proficiency and leaves no ineligible fallback', () => {
  freshState();
  const player = {
    posProficiency: { DC: 1, AMC: 15, AMR: 20 },
    _domain: { metaByPosition: { DC: 7, AMC: 4, AMR: 1 } },
  };
  for (const value of ['', 'invalid', '15', '15.9']) {
    state.filters.posMinProf = value;
    assert.deepEqual(m.bestMetaPosition(player), { pos: 'AMC', score: 4 });
  }
  state.filters.posMinProf = '20';
  assert.deepEqual(m.bestMetaPosition(player), { pos: 'AMR', score: 1 });
  state.filters.posMinProf = '1';
  assert.deepEqual(m.bestMetaPosition(player), { pos: 'DC', score: 7 });
  state.filters.posMinProf = '15';
  assert.equal(m.bestMetaPosition({
    posProficiency: { DC: 1 },
    _domain: { metaByPosition: { DC: 7 } },
  }), null);
});

test('Match Lab shares an outfield ceiling and scales GK independently', () => {
  freshState();
  const ceilings = {};
  for (const pos of m.META_POSITIONS) {
    const score = value => m.metaScore({ posArr: [pos], attrs: attrs(value), pressure: value });
    assert.equal(score(8), 0);
    ceilings[pos] = score(20);
    assert.ok(ceilings[pos] > 0 && ceilings[pos] <= 100 + 1e-6, pos);
  }
  assert.ok(Math.abs(ceilings.GK - 100) < 1e-6);
  assert.ok(Math.abs(ceilings.ST - 100) < 1e-6);
  assert.ok(ceilings.DM < ceilings.DC && ceilings.DC < ceilings.ST);
  const gain = pos => m.metaScore({ posArr: [pos], attrs: attrs(8, { JumpingReach: 15 }) });
  assert.ok(Math.abs(gain('DC') / gain('DM') - .32 / .06) < 1e-8);
});

test('Match Lab separates AMC and wing-backs and calibrates paired speed and proficiency', () => {
  freshState();
  m.applyMetaPreset(matchLab);
  const score = (pos, prof, extra = {}) => m.metaScore({ posProficiency: { [pos]: prof }, attrs: attrs(8, extra) });
  assert.equal(m.positionGroup('AMC'), 'AMC');
  assert.equal(m.positionGroup('AMR'), 'AM');
  assert.equal(m.positionGroup('WBR'), 'WB');
  assert.equal(m.positionGroup('DR'), 'FB');
  const single = score('ST', 20, { Pace: 13 }) + score('ST', 20, { Acceleration: 13 });
  assert.ok(Math.abs(score('ST', 20, { Pace: 13, Acceleration: 13 }) - single * 1.07) < 1e-8);
  assert.ok(Math.abs(score('MC', 16) + score('MC', 14) - 2 * score('MC', 15)) < 1e-8);
  assert.ok(Math.abs(score('GK', 10) / score('GK', 15) - .69 / .18) < 1e-8);
});

test('speed interaction rewards both attributes and personality penalties stop at six', () => {
  freshState();
  m.applyMetaPreset(matchLab);
  const score = fields => m.metaScore({ ...striker(1, 8), ...fields });
  for (const trait of ['professionalism', 'sportsmanship']) {
    assert.ok(score({ [trait]: 1 }) < score({ [trait]: 6 }));
    assert.equal(score({ [trait]: 6 }), score({ [trait]: 20 }));
    assert.equal(score({ [trait]: 0 }), score({}));
  }
  const interaction = Pace => score({ attrs: attrs(8, { Pace, Acceleration: 12 }) })
    - score({ attrs: attrs(8, { Pace }) }) - score({ attrs: attrs(8, { Acceleration: 12 }) });
  assert.ok(interaction(20) > interaction(12));
});

test('Match Lab includes DC Vision and estimates wide midfield from WB and wide AM', () => {
  const { DC, WM, WB, AM } = matchLab.position_weights;
  assert.equal(DC.Vision, .03 * 12);
  for (const key of ['Vision', 'Dribbling', 'Anticipation', 'Concentration']) {
    assert.ok(Math.abs(WM[key] - ((WB[key] ?? 0) + AM[key]) / 2) < 1e-10, key);
  }
});

test('Match Lab uses study curves, ignores unknown Vision and keeps negative scores', () => {
  freshState();
  m.applyMetaPreset(matchLab);
  const score = extra => m.metaScore({ posArr: ['AMR'], attrs: attrs(8, extra) });
  const gain = (key, from) => score({ [key]: from + 1 }) - score({ [key]: from });
  assert.ok(gain('JumpingReach', 10) > gain('JumpingReach', 6));
  assert.ok(gain('JumpingReach', 16) > gain('JumpingReach', 10));
  assert.ok(gain('Pace', 10) > gain('Pace', 14));
  assert.ok(gain('Stamina', 2) > gain('Stamina', 5));
  assert.equal(gain('WorkRate', 9), 0);
  assert.ok(score({ Anticipation: 1 }) < 0);
  assert.equal(score({ Vision: 0 }), 0);
  assert.ok(score({ Pace: 12, Acceleration: 12, JumpingReach: 15, Vision: 0, Strength: 4,
    WorkRate: 9, Finishing: 2, Balance: 6, Dribbling: 4, Stamina: 4, Concentration: 2, Anticipation: 1 }) > 0);
});

test('Meta and PA Meta prioritize proficiency, then score, unless a position is selected', () => {
  freshState();
  const player = {
    ...striker(1, 8, { JumpingReach: 20 }),
    posArr: ['AMR', 'MR'], posProficiency: { AMR: 20, MR: 19, DC: 1 },
  };
  for (const score of [m.metaScore, m.metaPaScore]) {
    assert.equal(score(player), score(player, 'AMR'));
    assert.ok(score(player, 'DC') > score(player));
    const tied = { ...striker(2, 8, { JumpingReach: 20 }), posProficiency: { AMR: 20, DC: 20 } };
    assert.equal(score(tied), score(tied, 'DC'));
  }
});

test('Match Lab rewards position-specific strengths', () => {
  freshState();
  m.applyMetaPreset(matchLab);
  const score = (pos, value, extra = {}) => m.metaScore({
    ...striker(1, value, extra), posArr: [pos], pressure: value,
  });
  for (const pos of ['GK', 'DC', 'DL', 'DM', 'MC', 'ML', 'AMC', 'ST']) {
    assert.ok(score(pos, 20) > score(pos, 15), pos);
    assert.equal(score(pos, 8), 0);
  }
  assert.ok(score('DC', 8, { JumpingReach: 18 }) > score('ML', 8, { JumpingReach: 18 }));
  const work = WorkRate => score('ST', 8, { WorkRate });
  assert.ok(work(12) - work(8) > work(16) - work(12));
});

// Keep meta view and caches deterministic for every test.
const freshState = () => {
  state.metaViewPos = null;
  state.meta = {};
  state.players = [];
  state.refYear = 2027;
  state.refDoy = 183;
};

const attrs = (value, extra = {}) => {
  const out = {};
  for (const key of Object.keys(m.ATTR_LABEL)) out[key] = value;
  return { ...out, ...extra };
};

const striker = (id, value = 12, extra = {}) => ({
  id,
  name: `Player ${id}`,
  posArr: ['ST'],
  ca: 120,
  pa: 150,
  attrs: attrs(value, extra),
});

test('abilityColorClass uses the FM five-band scale and supports inverse attributes', () => {
  assert.deepEqual(
    [1, 6, 11, 15, 18].map((value) => m.abilityColorClass(value)),
    [
      'text-red-400',
      'text-orange-300',
      'text-amber-300',
      'text-green-300',
      'text-emerald-400',
    ],
  );
  assert.equal(m.abilityColorClass(20, true), 'text-red-400');
  assert.equal(m.abilityColorClass(0), 'text-slate-300');
});

// ---------- roleScore / bestRoles ----------

test('roleScore returns null without attrs or for an unknown role', () => {
  freshState();
  assert.equal(m.roleScore({ id: 1 }, 'af'), null);
  assert.equal(m.roleScore({ attrs: attrs(10) }, 'not-a-role'), null);
});

test('roleScore stays inside the attribute range and is monotonic', () => {
  freshState();
  const low = m.roleScore({ attrs: attrs(8) }, 'af');
  const high = m.roleScore({ attrs: attrs(16) }, 'af');
  assert.ok(low >= 8 && low <= 20);
  assert.ok(high >= 8 && high <= 20);
  assert.ok(high > low, 'better attributes must produce a higher role score');
});

test('roleScore is deterministic for identical inputs', () => {
  freshState();
  assert.equal(m.roleScore({ attrs: attrs(13) }, 'cd'), m.roleScore({ attrs: attrs(13) }, 'cd'));
});

test('bestRoles is sorted descending, bounded by n and excludes nulls', () => {
  freshState();
  const roles = m.bestRoles(striker(1), 3);
  assert.ok(roles.length <= 3);
  for (let i = 1; i < roles.length; i++) assert.ok(roles[i - 1].score >= roles[i].score);
  assert.ok(roles.every((r) => r.score != null && Number.isFinite(r.score)));
});

test('bestRoles returns an empty list for a player with no attrs', () => {
  freshState();
  assert.deepEqual(m.bestRoles({ id: 1, posArr: ['ST'] }), []);
});

// ---------- teamGroup / isFree ----------

test('teamGroup maps team types to first, reserve and youth groups', () => {
  freshState();
  assert.equal(m.teamGroup({ teamType: 0 }), 'first');
  assert.equal(m.teamGroup({ teamType: 1 }), 'res');
  assert.equal(m.teamGroup({ teamType: 9 }), 'res');
  assert.equal(m.teamGroup({ teamType: 10 }), 'res');
  assert.equal(m.teamGroup({ teamType: 12, _domain: { teamGroup: 'res' } }), 'youth');
  assert.equal(m.teamGroup({ teamType: 11 }), 'youth');
  assert.equal(m.teamGroup({ teamType: 13 }), 'youth'); // U19/youth
  assert.equal(m.teamGroup({ teamType: 25 }), 'youth');
  assert.equal(m.teamGroup({ isYouth: true }), 'youth');
  assert.equal(m.teamGroup({ teamType: 0, isYouth: true }), 'first');
  assert.equal(m.teamGroup({ teamType: 10, isYouth: false }), 'res');
  assert.equal(m.teamGroup(0), 'first');
  assert.equal(m.teamGroup({ teamType: '0' }), 'first');
});

test('teamGroup returns null for missing or non-numeric team types', () => {
  freshState();
  assert.equal(m.teamGroup({}), null);
  assert.equal(m.teamGroup({ teamType: null }), null);
  assert.equal(m.teamGroup({ teamType: '' }), null);
  assert.equal(m.teamGroup({ teamType: 'free' }), null);
  assert.equal(m.teamGroup({ teamType: NaN }), null);
});

test('isFree treats clubless players as free unless they carry a national team or sentinel rep', () => {
  freshState();
  assert.equal(m.isFree({}), true);
  assert.equal(m.isFree({ clubRep: 0 }), true);
  assert.equal(m.isFree({ club: 'Arsenal' }), false);
  assert.equal(m.isFree({ nationalTeam: 'England' }), false);
  assert.equal(m.isFree({ nationalTeamId: 3 }), false);
  assert.equal(m.isFree({ clubRep: 5000 }), false);
  assert.equal(m.isFree({ clubRep: 0xffff }), false);
});

// ---------- monthsUntil ----------

test('monthsUntil is positive before expiry and negative after it', () => {
  freshState();
  state.meta.gameDate = '2027-01-01';
  const future = m.monthsUntil('2027-07-01');
  const past = m.monthsUntil('2026-07-01');
  assert.ok(future > 5 && future < 7);
  assert.ok(past < 0);
});

test('monthsUntil returns null for empty or invalid dates', () => {
  freshState();
  state.meta.gameDate = '2027-01-01';
  assert.equal(m.monthsUntil(null), null);
  assert.equal(m.monthsUntil(undefined), null);
  assert.equal(m.monthsUntil(''), null);
  assert.equal(m.monthsUntil('not-a-date'), null);
});

// ---------- staffTrainingStars ----------

test('staffTrainingStars returns null without staff attrs', () => {
  freshState();
  assert.equal(m.staffTrainingStars({ id: 1 }), null);
  assert.equal(m.staffTrainingStars({ id: 1, staffAttrs: {} }), null);
});

test('staffTrainingStars stays in the 0.5..5 star band and caches its result', () => {
  freshState();
  const coach = {
    id: 1,
    staffAttrs: {
      Aanvallen: 20,
      Tactisch: 20,
      Vastberadenheid: 20,
      LevelOfDiscipline: 20,
      Motiveren: 20,
    },
  };
  const stars = m.staffTrainingStars(coach, 'coachAttTac');
  assert.ok(stars >= 0.5 && stars <= 5);
  assert.equal(m.staffTrainingStars(coach, 'coachAttTac'), stars);
  assert.equal(coach._staffTrainingStars.coachAttTac, stars);
});

test('staffTrainingStars returns null when a required secondary attribute is missing', () => {
  freshState();
  const coach = {
    id: 1,
    staffAttrs: {
      Aanvallen: 18,
      Vastberadenheid: 15,
      LevelOfDiscipline: 15,
      Motiveren: 15,
    },
  };
  assert.equal(m.staffTrainingStars(coach, 'coachAttTac'), null);
});

test('staffTrainingStars scores a single-attribute category and ignores extras', () => {
  freshState();
  const coach = {
    id: 1,
    staffAttrs: {
      Fitheid: 20,
      Vastberadenheid: 20,
      LevelOfDiscipline: 20,
      Motiveren: 20,
    },
  };
  const stars = m.staffTrainingStars(coach, 'coachFitStrength');
  assert.ok(stars >= 0.5 && stars <= 5);
});

test('staff preferred roles use FM27 family indexes, including ties', () => {
  freshState();
  assert.deepEqual(m.preferredStaffJobFamilyIds({ prefJob: [1, 2] }), [1, 2]);
  assert.deepEqual(m.preferredStaffJobFamilyLabels({ prefJob: [1, 2] }), ['Assistant manager', 'Coach']);
  assert.equal(m.preferredJobLabel({ prefJob: [5], jobId: 34 }), 'Goalkeeping coach');
  assert.equal(m.staffRoleKey({ prefJob: [1, 2] }), 'Assistant manager');
  assert.equal(m.JOB_LABEL[58], 'Recruitment analyst');
  assert.equal(m.JOB_LABEL[60], 'Performance analyst');
  assert.equal(m.JOB_LABEL[62], 'Head performance analyst');
});

test('board family is not recruitable even without a contract job ID', () => {
  freshState();
  assert.equal(m.isRecruitableStaff({ prefJob: [8] }), false);
  assert.equal(m.isRecruitableStaff({ prefJob: [2] }), true);
});

// ---------- projectAttrs ----------

test('projectAttrs returns null when there is no potential to project', () => {
  freshState();
  assert.equal(m.projectAttrs({ ca: 150, pa: 150, attrs: attrs(10) }), null);
  assert.equal(m.projectAttrs({ ca: 150, pa: 120, attrs: attrs(10) }), null);
  assert.equal(m.projectAttrs({ ca: 120, pa: 150 }), null);
  assert.equal(m.projectAttrs({}), null);
});

test('projectAttrs never exceeds 20 and never projects hidden attributes', () => {
  freshState();
  const projected = m.projectAttrs({ ...striker(1, 19), ca: 100, pa: 190 });
  assert.ok(projected);
  for (const value of Object.values(projected)) {
    assert.ok(value >= 0 && value <= 20, `attribute ${value} must stay within 0..20`);
  }
  for (const hidden of ['Consistency', 'ImportantMatches', 'Versatility', 'InjuryProneness', 'Dirtiness']) {
    assert.equal(hidden in projected, false);
  }
});

test('new projection floors attributes before scoring and keeps fractional PA Meta', () => {
  freshState();
  m.applyMetaPreset(matchLab);
  const p = { ...striker(1, 10), age: 17, ca: 100, pa: 160 };
  const projected = m.projectAttrs(p);
  assert.equal(projected.Leadership, 11);
  assert.equal(projected.Pace, 13);
  assert.ok(Object.values(projected).every(Number.isInteger));
  const score = m.metaPaScore(p);
  assert.equal(score, m.metaScore({ ...striker(2), attrs: projected }));
  assert.ok(!Number.isInteger(score));
});

test('legacy projection uses the full CA gap and age-adjusted physical gains', t => {
  freshState();
  m.applyMetaPreset({ ...matchLab, projection_mode: 'legacy' });
  t.after(() => m.applyMetaPreset(matchLab));
  const p = { ...striker(1, 10), ca: 80, pa: 170 };
  const young = m.projectAttrs({ ...p, age: 18 });
  const older = m.projectAttrs({ ...p, age: 31 });
  assert.equal(young.Pace, 14);
  assert.equal(older.Pace, 10);
  assert.equal(young.Finishing, older.Finishing);
  assert.ok(young.Finishing > 10);
  assert.equal(m.projectAttrs({ ...p, attrs: { Vision: 0 } }).Vision, undefined);
});

test('projectAttrs is monotonic in PA and deterministic', () => {
  freshState();
  const base = striker(1, 10);
  const low = m.projectAttrs({ ...base, ca: 110, pa: 130 });
  const high = m.projectAttrs({ ...base, ca: 110, pa: 190 });
  assert.ok(low && high);
  for (const key of Object.keys(low)) assert.ok(high[key] >= low[key]);
  assert.deepEqual(m.projectAttrs({ ...base, ca: 110, pa: 130 }), low);
});

// ---------- metaScore / metaPaScore ----------

test('metaScore and metaPaScore are null for records with no attributes', () => {
  freshState();
  for (const record of [{ id: 1, name: 'Only id and name' }, { id: 2 }, {}]) {
    assert.equal(m.metaScore(record), null);
    assert.equal(m.metaPaScore(record), null);
  }
});

test('metaScore is deterministic and caches on the player', () => {
  freshState();
  const p = striker(1);
  const score = m.metaScore(p);
  assert.ok(Number.isFinite(score));
  assert.equal(m.metaScore(p), score);
  assert.equal(m.metaScore(striker(2)), score);
  assert.equal(p._meta, score);
});

test('metaScore is monotonic in a positively weighted attribute', () => {
  freshState();
  const low = m.metaScore(striker(1, 12));
  const high = m.metaScore(striker(2, 12, { Pace: 18, Acceleration: 18 }));
  assert.ok(high > low);
});

test('metaPaScore is never below metaScore', () => {
  freshState();
  const p = striker(1, 10);
  const meta = m.metaScore(p);
  const pa = m.metaPaScore(p);
  assert.ok(Number.isFinite(meta));
  assert.ok(Number.isFinite(pa));
  assert.ok(pa >= meta);
});

test('metaScoresByPosition is sorted by effective score and returns [] without attrs', () => {
  freshState();
  assert.deepEqual(m.metaScoresByPosition(striker(1), null), []);
  const full = { ...striker(1), posArr: ['GK', 'DC', 'ST'] };
  const rows = m.metaScoresByPosition(full, full.attrs);
  assert.ok(rows.length >= 3);
  for (let i = 1; i < rows.length; i++) assert.ok(rows[i - 1].effectiveMeta >= rows[i].effectiveMeta);
  assert.ok(rows.every((r) => Number.isFinite(r.effectiveMeta)));
});

test('meta position selector only accepts canonical FM positions', () => {
  freshState();
  assert.equal(m.normalizeMetaPosition('SW'), null);
  assert.equal(m.normalizeMetaPosition('DR'), 'DR');
  assert.deepEqual(m.META_POSITIONS, m.POS_ORDER);
});

// ---------- partial records never throw ----------

test('model helpers tolerate partial player records without throwing', () => {
  freshState();
  const partial = { id: 1, name: 'Partial' };
  assert.doesNotThrow(() => {
    m.metaScore(partial);
    m.metaPaScore(partial);
    m.metaGroup(partial);
    m.metaPaGroup(partial);
    m.bestRoles(partial);
    m.projectAttrs(partial);
    m.teamGroup(partial);
    m.isFree(partial);
    m.getAge(partial);
    m.roleScore(partial, 'af');
    m.staffTrainingStars(partial);
  });
  assert.equal(m.metaScore(partial), null);
  assert.equal(m.bestRoles(partial).length, 0);
});

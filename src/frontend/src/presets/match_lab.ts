import type { PresetData, WeightSegment } from '../lib/presets';

// https://github.com/caiograco289/Fm-Match-Lab/tree/main/docs/studies
// Study 13b: Gegenpress xPts per season per level. For forwards, add
// conversion only (0.6 points/goal), subtracting Strength's existing xG.
const st = { Acceleration: .20, Pace: .21, JumpingReach: .19, Stamina: .07, Anticipation: .10, Balance: .09, Dribbling: .05, Concentration: .06, Vision: .02, Strength: .03 + .6 * (.18 - .06), Finishing: .6 * .21 };
const am = { Acceleration: .15, Pace: .17, JumpingReach: .10, Stamina: .10, Anticipation: .07, Balance: .03, Dribbling: .07, Concentration: .03, Vision: .01, Strength: .02 + .6 * (.19 - .06), Finishing: .6 * .09 };
const dm = { Acceleration: .15, Pace: .12, JumpingReach: .06, Stamina: .09, Anticipation: .07, Balance: .04, Dribbling: .02, Concentration: .02, Vision: .05, Strength: .04 };
const fb = { Acceleration: .17, Pace: .17, JumpingReach: .08, Stamina: .10, Anticipation: .07, Balance: .06, Dribbling: .08, Concentration: .07, Strength: .02 };
const dc = { Acceleration: .20, Pace: .13, JumpingReach: .32, Stamina: .08, Anticipation: .10, Balance: .10, Dribbling: .03, Concentration: .05, Strength: .04 };
// Keeper points, since xPts misses saves.
const gk = { Agility: .58, Reflexes: .50, AerialReach: .16, Acceleration: .16, Determination: .12, Handling: .05 };

type Profile = Record<string, number>;
function average(a: Profile, b: Profile): Profile {
  return Object.fromEntries(Object.keys({ ...a, ...b }).map(k => [k, ((a[k] ?? 0) + (b[k] ?? 0)) / 2]));
}

// Study 12: preserve each positional mean slope over levels 1–20.
const curves: Record<string, [number, number, number]> = {
  Acceleration: [11, .082, .049],
  Pace: [13, .073, .038],
  JumpingReach: [9, .019, .047],
  Stamina: [4, .092, .026],
};
function curve(rate: number, [knee, low, high]: number[]): WeightSegment[] {
  const scale = 19 * rate / ((knee - 1) * low + (20 - knee) * high);
  return [
    { from: knee, to: 20, pts: scale * high * (20 - knee) },
    { from: 1, to: knee, pts: scale * low * (knee - 1) },
  ];
}

const baseline = 8;
const weights: PresetData['position_weights'] = {};
const scales: Record<string, number> = {};
// Study 17: approximate own-position cost per player over five levels.
const proficiency = .10 * 38 / 10 / 2;
const profiles = { GK: gk, DC: dc, FB: fb, DM: dm, MC: average(dm, am), WM: average(fb, am), AM: am, ST: st };
for (const [group, profile] of Object.entries(profiles)) {
  // Study 21: 20 -> 15 costs a keeper ~0.18 goals per match. Encode
  // the different proficiency rate using the preset's group divisor.
  const keeper = group === 'GK';
  const factor = keeper ? proficiency / (.18 * 38 * .6) : 1;
  const row: PresetData['position_weights'][string] = {};
  for (const [attr, rate] of Object.entries(profile)) {
    row[attr] = !keeper && curves[attr] ? curve(rate, curves[attr]) : rate * (20 - baseline) * factor;
  }
  // Studies 11/12: approximate squad effects per player. Work Rate
  // flattens at 9; interpolate the low Pressure penalty up to baseline.
  if (!keeper) row.WorkRate = [
    { from: 9, to: 20, pts: 0 },
    { from: 3, to: 9, pts: .17 * 38 / 10 },
    { from: 1, to: 3, pts: .31 * 38 / 10 },
  ];
  row.Pressure = [
    { from: baseline, to: 20, pts: 0 },
    { from: 1, to: baseline, pts: .15 * 38 / 11 * factor },
  ];
  weights[group] = row;
  const maximum = Object.values(row).reduce<number>((sum, weight) => sum + (typeof weight === 'number'
    ? weight
    : weight.reduce((total, s) => total + s.pts * Math.max(0, s.to - Math.max(baseline, s.from)) / (s.to - s.from), 0)), 0);
  scales[group] = maximum / 100;
}

export default {
  name: 'FM27 Match Lab',
  baseline,
  ignore_zero_attributes: true,
  proficiency_baseline: 20,
  proficiency_test: { points: proficiency, range: 5 },
  group_scale: scales,
  position_weights: weights,
} satisfies PresetData;

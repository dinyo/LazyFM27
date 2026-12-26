import type { PresetData, WeightSegment } from '../lib/presets';

// https://github.com/caiograco289/Fm-Match-Lab/tree/main/docs/studies
// Study 13b: Gegenpress xPts per season per level. For forwards, add
// conversion only (0.6 points/goal), subtracting Strength's existing xG.
const st = { Acceleration: .20, Pace: .21, JumpingReach: .19, Stamina: .07, Anticipation: .10, Balance: .09, Dribbling: .05, Concentration: .06, Vision: .02, Strength: .03 + .6 * (.18 - .06), Finishing: .6 * .21 };
const am = { Acceleration: .15, Pace: .17, JumpingReach: .10, Stamina: .10, Anticipation: .07, Balance: .03, Dribbling: .07, Concentration: .03, Vision: .01, Strength: .02 + .6 * (.19 - .06), Finishing: .6 * .09 };
const dm = { Acceleration: .15, Pace: .12, JumpingReach: .06, Stamina: .09, Anticipation: .07, Balance: .04, Dribbling: .02, Concentration: .02, Vision: .05, Strength: .04 };
const fb = { Acceleration: .17, Pace: .17, JumpingReach: .08, Stamina: .10, Anticipation: .07, Balance: .06, Dribbling: .08, Concentration: .07, Strength: .02 };
const dc = { Acceleration: .20, Pace: .13, JumpingReach: .32, Stamina: .08, Anticipation: .10, Balance: .10, Dribbling: .03, Concentration: .05, Vision: .03, Strength: .04 };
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
// Catenaccio: retain proxies for unpublished attributes.
const amc = { ...am, Acceleration: .21, Pace: .24, JumpingReach: .13, Stamina: .09, Balance: .07, Dribbling: .10, Finishing: .6 * .12 };
const wb = { ...fb, Acceleration: .14, Pace: .13, JumpingReach: .09, Stamina: .08, Anticipation: .03, Balance: .02, Dribbling: .09 };
const profiles = { GK: gk, DC: dc, FB: fb, WB: wb, DM: dm, MC: average(dm, amc), WM: average(wb, am), AM: am, AMC: amc, ST: st };
const synergies: NonNullable<PresetData['synergies']> = {};
const speedBonuses: Record<string, number> = {};
let outfieldMaximum = 0;
// Approximate pooled curvature, preserving each group's mean slope over 8–17.
function jumping(rate: number): WeightSegment[] {
  const value = (v: number) => rate * Math.max(0, v - 7) ** 2 / 11;
  return [17, 14, 11, 9, 7, 1].map((from, i, levels) => {
    const to = levels[i - 1] ?? 20;
    return { from, to, pts: value(to) - value(from) };
  });
}
for (const [group, profile] of Object.entries(profiles)) {
  const keeper = group === 'GK';
  const row: PresetData['position_weights'][string] = {};
  for (const [attr, rate] of Object.entries(profile)) {
    row[attr] = attr === 'JumpingReach' ? jumping(rate)
      : !keeper && curves[attr] ? curve(rate, curves[attr]) : rate * (20 - baseline);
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
    { from: 1, to: baseline, pts: .15 * 38 / 11 },
  ];
  // Study 27 tested squad extremes. Use small penalties only below 6.
  row.Professionalism = [{ from: 6, to: 20, pts: 0 }, { from: 1, to: 6, pts: .12 }];
  row.Sportsmanship = [{ from: 6, to: 20, pts: 0 }, { from: 1, to: 6, pts: .06 }];
  weights[group] = row;
  const gain = (w: number | WeightSegment[], v: number) => typeof w === 'number'
    ? w * (v - baseline) / (20 - baseline)
    : w.reduce((sum, s) => sum + s.pts * Math.max(0, Math.min(v, s.to) - Math.max(baseline, s.from)) / (s.to - s.from), 0);
  const maximum = Object.values(row).reduce<number>((sum, w) => sum + gain(w, 20), 0);
  // Blend the weaker attribute and product; retain +7% at 8 -> 13.
  const progress = 5 / (20 - baseline);
  const bonus = keeper ? 0 : .07 * (gain(row.Pace, 13) + gain(row.Acceleration, 13)) / ((progress + progress ** 2) / 2);
  if (keeper) scales.GK = maximum / 100;
  else {
    speedBonuses[group] = bonus;
    outfieldMaximum = Math.max(outfieldMaximum, maximum + bonus);
  }
}

// The engines scale attributes and proficiency but add synergy in final units.
for (const [group, bonus] of Object.entries(speedBonuses)) {
  scales[group] = outfieldMaximum / 100;
  synergies[group] = [{ attributes: ['Pace', 'Acceleration'], blendProduct: true, from: baseline, to: 20, points: bonus / scales[group] }];
}

export default {
  name: 'FM27 Match Lab',
  baseline,
  ignore_zero_attributes: true,
  player_fields: { Professionalism: 'professionalism', Sportsmanship: 'sportsmanship' },
  proficiency_baseline: 20,
  // Studies 17 and 21. Extrapolate below 10, the lowest measured level.
  proficiency_test: {
    segments: [{ from: 10, to: 20, pts: .38 }, { from: 1, to: 10, pts: .38 * 2 * .9 }],
    by_group: { GK: [
      { from: 15, to: 20, pts: .18 * 38 * .6 },
      { from: 10, to: 15, pts: (.69 - .18) * 38 * .6 },
      { from: 1, to: 10, pts: (.69 - .18) * 38 * .6 * 9 / 5 },
    ] },
  },
  synergies,
  group_scale: scales,
  position_weights: weights,
} satisfies PresetData;

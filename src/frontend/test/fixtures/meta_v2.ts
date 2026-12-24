import type { PresetData } from '../../src/lib/presets';

// Relative scouting priorities, not measured match coefficients.
// https://fm-arena.com/threads/player-attributes.59/
// https://fm-arena.com/threads/inside-the-fm27-match-engine-how-it-actually-works.140/
const priorities: Record<string, Record<string, number>> = {
  DC: { JumpingReach: 24, Acceleration: 20, Pace: 18, Stamina: 10, Anticipation: 9, Balance: 5, Strength: 4, Concentration: 4, Heading: 2 },
  FB: { Pace: 23, Acceleration: 21, Stamina: 17, Dribbling: 10, Anticipation: 9, JumpingReach: 6, Concentration: 4, Crossing: 2 },
  DM: { Acceleration: 22, Pace: 18, Stamina: 15, Anticipation: 11, JumpingReach: 10, Strength: 6, Concentration: 5, Agility: 4, Dribbling: 3 },
  MC: { Acceleration: 20, Pace: 19, Stamina: 16, Anticipation: 12, JumpingReach: 8, Dribbling: 7, Balance: 5, Concentration: 4, Finishing: 2, Passing: 1 },
  WM: { Pace: 24, Acceleration: 22, Dribbling: 16, Stamina: 14, Anticipation: 9, Agility: 4, Finishing: 3, Crossing: 2, JumpingReach: 2 },
  AM: { Acceleration: 22, Pace: 20, Dribbling: 15, Anticipation: 12, Stamina: 11, Finishing: 7, JumpingReach: 5, Agility: 3, Vision: 1 },
  ST: { Acceleration: 22, Pace: 21, JumpingReach: 17, Anticipation: 11, Finishing: 9, Stamina: 8, Dribbling: 7, Heading: 3 },
};

// Each weight is the total gain from baseline 8 to 20. Below the
// breakpoint the per-level gain is four times the gain above it.
function tapered(weight: number, breakpoint: number) {
  const rate = weight / (breakpoint - 8 + (20 - breakpoint) / 4);
  return [
    { from: 1, to: breakpoint, pts: rate * (breakpoint - 1) },
    { from: breakpoint, to: 20, pts: rate * (20 - breakpoint) / 4 },
  ];
}

const weights: PresetData['position_weights'] = {
  GK: { Agility: 32, Reflexes: 32, AerialReach: 10, Acceleration: 7, Pace: 4, Concentration: 5, Handling: 4, CommandOfArea: 2, Pressure: 2 },
};
for (const [group, profile] of Object.entries(priorities)) {
  const raw = { Strength: 2, Balance: 2, Concentration: 3, WorkRate: 2, Determination: 1, ...profile };
  const scale = 100 / Object.values(raw).reduce((sum, value) => sum + value, 0);
  weights[group] = {};
  for (const [attr, value] of Object.entries(raw)) {
    const weight = value * scale;
    const breakpoint = attr === 'Anticipation' ? 16 :
      ['Strength', 'Balance', 'Concentration', 'WorkRate', 'Determination'].includes(attr) ? 12 : 0;
    weights[group][attr] = breakpoint ? tapered(weight, breakpoint) : weight;
  }
}

export default {
  name: 'FM27 Meta v2',
  baseline: 8,
  proficiency_baseline: 20,
  proficiency_test: { points: 1.945946, range: 5 },
  group_scale: Object.fromEntries(Object.keys(weights).map(group => [group, 1])),
  position_weights: weights,
  // Reserve two of the keeper's 100 points for the existing speed combination.
  synergies: { GK: [{ attributes: ['Acceleration', 'Pace'], from: 12, to: 16, points: 2 }] },
} satisfies PresetData;

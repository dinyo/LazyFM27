import { developmentData as config } from './developmentData';

type Group = keyof typeof config.profiles;
const positions: Record<string, string> = config.positions;
const hidden = new Set(config.hidden);

function primaryGroups(p: any): Group[] {
  const prof = p.posProficiency ?? {};
  const hasProf = Object.keys(prof).length > 0;
  let best = -1;
  const groups = new Set<Group>();
  for (const pos of hasProf ? Object.keys(prof) : p.posArr ?? []) {
    const level = hasProf ? prof[pos] : 0;
    if (!positions[pos] || level < best) continue;
    if (level > best) groups.clear();
    best = level;
    groups.add(positions[pos] as Group);
  }
  return groups.size ? [...groups].sort() : ['MC'];
}

function jumpLimit(height: number, age: number, current: number) {
  if (!(height >= 130 && height <= 230)) return 20;
  const index = Math.max(0, Math.min(config.jumpP95.length - 1, Math.round((height - 160) / 5)));
  const reference = config.jumpP95[index] + Math.max(0, 19 - age) * .5;
  return Math.min(20, 4 + .8 * Math.max(current, reference));
}

// Mirror projection_development.go. Floor only after combining all tied groups.
export function projectDevelopment(p: any, age?: number | null): Record<string, number> | null {
  if (!(p.ca > 0 && p.pa > p.ca && p.pa <= 200) || !p.attrs) return null;
  const groups = primaryGroups(p);
  const out: Record<string, number> = {};
  for (const [key, value] of Object.entries<number>(p.attrs)) {
    if (!hidden.has(key) && value > 0 && value <= 20) out[key] = value;
  }
  const year = Math.max(15, Math.floor(age || 23));
  for (const group of groups) {
    const gains = groupGains(p, year, group);
    for (const [key, gain] of Object.entries(gains)) out[key] += gain / groups.length;
  }
  for (const key in out) out[key] = Math.min(20, Math.floor(out[key]));
  return out;
}

function groupGains(p: any, age: number, group: Group) {
  const keeper = group === 'GK';
  const profile = config.profiles[group];
  const trait = (v: number) => v > 0 && v <= 20 ? (v - 10) / 10 : 0;
  const factor = 1 + .06 * trait(p.professionalism) + .03 * trait(p.ambition)
    + .03 * trait(p.attrs.Determination) - .03 * trait(p.attrs.InjuryProneness);
  const gains: Record<string, number> = {};
  let left = (p.pa - p.ca) * Math.min(1, .85 + (factor - 1) / 2);
  let year = age;
  let ca = p.ca;
  while (left > 1e-9) {
    const band = (keeper ? config.keeper : config.outfield).find(b => year <= b[0]);
    if (!band) break;
    const [, capacity, ...rates] = band;
    const growth = Math.min(left, capacity * factor);
    const shares = rates.map((rate, i) => rate * profile.share[i]);
    const total = shares[0] + shares[1] + shares[2];
    let points = 0;
    const target = ca + growth;
    for (const [limit, fieldRate, keeperRate] of config.caRates) {
      const part = Math.max(0, Math.min(target, limit) - ca);
      points += part * (keeper ? keeperRate : fieldRate);
      ca += part;
      if (target <= limit) break;
    }
    const budget = shares.map(share => points * share / total);
    left -= growth;
  const categories = [config.physical, keeper ? config.keeping : config.technical, config.mental];
  categories.forEach((keys, i) => {
    const weights = keys.map(key => {
      const v = p.attrs[key] + (gains[key] ?? 0);
      if (!(v > 0 && v < 20)) return 0;
      const priority = profile.focus.includes(key) ? 1.25 : config.secondary.includes(key) ? .65 : 1;
      return priority * Math.min(1, (20 - v) / 10);
    });
    let remaining = budget[i];
    while (remaining > 1e-9) {
      const total = weights.reduce((a, b) => a + b, 0);
      if (!total) break;
      const unit = remaining / total;
      remaining = 0;
      keys.forEach((key, j) => {
        if (!weights[j]) return;
        const v = p.attrs[key];
        const limit = key === 'JumpingReach' ? jumpLimit(p.height, age, v) : 20;
        const requested = (gains[key] ?? 0) + unit * weights[j];
        gains[key] = Math.min(limit - v, requested);
        if (requested > gains[key]) {
          remaining += requested - gains[key];
          weights[j] = 0;
        }
      });
    }
  });
    year++;
  }
  return gains;
}

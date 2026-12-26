import profiles from './growth.json' with { type: 'json' };

const POS_ATTR_PROFILE: Record<string, Record<string, number[]>> = profiles;
const PHYS_ATTRS = new Set([
  'Acceleration',
  'Agility',
  'Balance',
  'JumpingReach',
  'NaturalFitness',
  'Pace',
  'Stamina',
  'Strength',
]);
const HIDDEN_ATTRS = new Set([
  'Consistency',
  'ImportantMatches',
  'Versatility',
  'InjuryProneness',
  'Dirtiness',
]);
function physGrowthFactor(age: number | null | undefined): number {
  if (age == null) return 0.6;
  if (age <= 20) return 1.0;
  if (age <= 23) return 0.8;
  if (age <= 26) return 0.55;
  if (age <= 29) return 0.3;
  if (age <= 32) return 0.12;
  return 0.05;
}
const POS_CA_ANCHORS = [80, 110, 140, 170];
const POS_GROUP_OF: Record<string, string> = {
  GK: 'GK',
  SW: 'DC',
  DC: 'DC',
  DL: 'FB',
  DR: 'FB',
  WBL: 'FB',
  WBR: 'FB',
  DM: 'DM',
  MC: 'MC',
  ML: 'W',
  MR: 'W',
  AML: 'W',
  AMR: 'W',
  AMC: 'AMC',
  ST: 'ST',
};
function posGroupsOf(p: any): string[] {
  const positions = Object.keys(p.posProficiency ?? {}).length ? Object.keys(p.posProficiency) : p.posArr || [];
  const groups: string[] = [
    ...new Set<string>(
      positions.map((x: string) => POS_GROUP_OF[x]).filter((g: string) => !!POS_ATTR_PROFILE[g]),
    ),
  ];
  return groups.length ? groups : ['ALL'];
}
function posNorm(a: number[], ca: number): number {
  if (ca <= 80) return a[0] - ((80 - ca) * (a[1] - a[0])) / 30;
  if (ca >= 170) return a[3] + ((ca - 170) * (a[3] - a[2])) / 30;
  for (let i = 1; i < 4; i++)
    if (ca <= POS_CA_ANCHORS[i])
      return a[i - 1] + ((a[i] - a[i - 1]) * (ca - POS_CA_ANCHORS[i - 1])) / 30;
  return a[3];
}

export function projectGrowth(p: any, age?: number | null): Record<string, number> | null {
  if (!p.ca || !p.pa || p.pa <= p.ca || !p.attrs) return null;
  const physF = age == null || age <= 23 ? 1 : physGrowthFactor(age);
  const groups = posGroupsOf(p);
  const proj: Record<string, number> = {};
  for (const k of Object.keys(p.attrs)) {
    if (HIDDEN_ATTRS.has(k) || !(p.attrs[k] > 0)) continue;
    let d = 0;
    let n = 0;
    for (const g of groups) {
      const a = POS_ATTR_PROFILE[g][k];
      if (a) {
        d += Math.max(0, posNorm(a, p.pa) - posNorm(a, p.ca));
        n++;
      }
    }
    d = n ? d / n : 0;
    if (PHYS_ATTRS.has(k)) d *= physF;
    proj[k] = Math.min(20, Math.round(p.attrs[k] + d));
  }
  return proj;
}

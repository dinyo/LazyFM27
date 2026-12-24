// Player and staff models. Logic and constants are ported from the FM27 feature
// scripts; only the presentation/DOM parts were left behind.
import { rowsById, state } from '../stores/state';
import matchLab from '../presets/match_lab';
import { fmtMoney } from './format';

// ---------- labels ----------
export const ATTR_LABEL: Record<string, string> = {
  Corners: 'Corners',
  Crossing: 'Crossing',
  Dribbling: 'Dribbling',
  Finishing: 'Finishing',
  FirstTouch: 'First Touch',
  FreeKicks: 'Free Kicks',
  Heading: 'Heading',
  LongShots: 'Long Shots',
  LongThrows: 'Long Throws',
  Marking: 'Marking',
  Passing: 'Passing',
  PenaltyTaking: 'Penalty Taking',
  Tackling: 'Tackling',
  Technique: 'Technique',
  Aggression: 'Aggression',
  Anticipation: 'Anticipation',
  Bravery: 'Bravery',
  Composure: 'Composure',
  Concentration: 'Concentration',
  Decisions: 'Decisions',
  Determination: 'Determination',
  Flair: 'Flair',
  Leadership: 'Leadership',
  OffTheBall: 'Off the Ball',
  Positioning: 'Positioning',
  Teamwork: 'Teamwork',
  Vision: 'Vision',
  WorkRate: 'Work Rate',
  Acceleration: 'Acceleration',
  Agility: 'Agility',
  Balance: 'Balance',
  JumpingReach: 'Jumping Reach',
  NaturalFitness: 'Natural Fitness',
  Pace: 'Pace',
  Stamina: 'Stamina',
  Strength: 'Strength',
  AerialReach: 'Aerial Reach',
  CommandOfArea: 'Command of Area',
  Communication: 'Communication',
  Eccentricity: 'Eccentricity',
  Handling: 'Handling',
  Kicking: 'Kicking',
  OneOnOnes: 'One on Ones',
  Punching: 'Punching',
  Reflexes: 'Reflexes',
  RushingOut: 'Rushing Out',
  Throwing: 'Throwing',
};
export const attrName = (key: string): string => ATTR_LABEL[key] ?? key;

/** FM-style five-band colouring for 1–20 ability values. */
export function abilityColorClass(value: number | null | undefined, inverse = false): string {
  const raw = Number(value);
  if (!Number.isFinite(raw) || raw <= 0) return 'text-slate-300';
  const score = inverse ? 21 - raw : raw;
  if (score >= 18) return 'text-emerald-400';
  if (score >= 15) return 'text-green-300';
  if (score >= 11) return 'text-amber-300';
  if (score >= 6) return 'text-orange-300';
  return 'text-red-400';
}

export const STAFF_ATTR_LABEL: Record<string, string> = {
  Aanvallen: 'Attacking',
  Verdedigen: 'Defending',
  Fitheid: 'Fitness',
  Balbezit: 'Possession',
  Technisch: 'Technical',
  Tactisch: 'Tactical',
  Standaardsituaties: 'Set Pieces',
  Vastberadenheid: 'Determination',
  LevelOfDiscipline: 'Level of Discipline',
  'Man-management': 'Man Management',
  Motiveren: 'Motivating',
  Oordeel_vermogen: 'Judging Player Ability',
  Oordeel_potentie: 'Judging Player Potential',
  Oordeel_staf: 'Judging Staff Ability',
  Onderhandelen: 'Negotiating',
  Tactische_kennis: 'Tactical Knowledge',
  Fysiotherapie: 'Physiotherapy',
  Sportwetenschap: 'Sports Science',
  Data_analyse: 'Data Analysis',
  Jeugd: 'Working With Youngsters',
  KV_distributie: 'GK Distribution',
  KV_vangen: 'GK Handling',
  KV_reflexen: 'GK Shot Stopping',
};
export const staffAttrName = (key: string): string =>
  STAFF_ATTR_LABEL[key] ?? key.replace(/_/g, ' ');
export const isStaffAttrKey = (k: string): boolean => typeof k === 'string' && k in STAFF_ATTR_LABEL;

// Stable job IDs are preferred; localized names from older reader builds are
// mapped so the English UI never shows a raw Dutch label.
export const JOB_LABEL: Record<number, string> = {
  1: 'Player',
  2: 'Coach',
  3: 'Player/Coach',
  4: 'Chairman',
  6: 'Director',
  8: 'Managing director',
  10: 'Director of football',
  12: 'Physio',
  14: 'Scout',
  16: 'Manager',
  17: 'Player/Manager',
  20: 'Assistant manager',
  21: 'Player/Assistant manager',
  22: 'Set Piece Coach',
  24: 'General manager',
  26: 'Fitness coach',
  27: 'Player/Fitness coach',
  34: 'Goalkeeping coach',
  35: 'Player/GK coach',
  36: 'Head of data analysis',
  38: 'Club doctor',
  40: 'Head of sports science',
  42: 'Data analyst',
  44: 'Chief scout',
  45: 'Player/Chief scout',
  46: 'Doctor',
  48: 'Sports scientist',
  49: 'Player/Youth coach',
  50: 'Head physio',
  52: 'U19 manager',
  54: 'First-team coach',
  58: 'Recruitment analyst',
  60: 'Performance analyst',
  62: 'Head performance analyst',
  64: 'Head of youth development',
  65: 'Player/Head of youth',
  66: 'Owner',
  70: 'President',
  86: 'Loan manager',
  88: 'Technical director',
  144: 'Caretaker manager',
};
export const PREFERRED_JOB_LABEL: Record<number, string> = {
  ...JOB_LABEL,
  16: 'Head Coach',
  17: 'Player/Head Coach',
  20: 'Assistant Coach',
  21: 'Player/Assistant Coach',
};
const LEGACY_JOB_LABEL: Record<string, string> = {
  Speler: 'Player',
  Coach: 'Coach',
  'Speler/Coach': 'Player/Coach',
  Voorzitter: 'Chairman',
  Directeur: 'Director',
  'Algemeen directeur': 'Managing director',
  'Technisch directeur': 'Technical director',
  Fysiotherapeut: 'Physio',
  Scout: 'Scout',
  Manager: 'Manager',
  'Speler/Manager': 'Player/Manager',
  'Assistent-manager': 'Assistant manager',
  'Speler/Assistent-manager': 'Player/Assistant manager',
  'Media-analist': 'Set Piece Coach',
  'Algemeen manager': 'General manager',
  Fitnesscoach: 'Fitness coach',
  'Speler/Fitnesscoach': 'Player/Fitness coach',
  Keeperstrainer: 'Goalkeeping coach',
  'Speler/Keeperstrainer': 'Player/GK coach',
  'Hoofd data-analyse': 'Head of data analysis',
  Clubarts: 'Club doctor',
  'Hoofd sportwetenschap': 'Head of sports science',
  'Data-analist': 'Data analyst',
  Hoofdscout: 'Chief scout',
  'Speler/Hoofdscout': 'Player/Chief scout',
  Arts: 'Doctor',
  Sportwetenschapper: 'Sports scientist',
  'Speler/Jeugdtrainer': 'Player/Youth coach',
  'Hoofd fysiotherapie': 'Head physio',
  'U19-manager': 'U19 manager',
  'Trainer eerste elftal': 'First-team coach',
  'Hoofd jeugdopleiding': 'Head of youth development',
  'Speler/Hoofd jeugd': 'Player/Head of youth',
  Staflid: 'Staff',
  Eigenaar: 'Owner',
  President: 'President',
  Loanmanager: 'Loan manager',
  'Interim-manager': 'Caretaker manager',
  'Analist rekrutering': 'Recruitment analyst',
  'Prestatie analist': 'Performance analyst',
  'Hoofd performance analyse': 'Head performance analyst',
};

// `prefJob` is not a contract job ID. FM stores the preferred role as one or
// more indexes into this 15-family table; ties are valid and are kept.
export const STAFF_JOB_FAMILY_LABELS = [
  'Manager',
  'Assistant manager',
  'Coach',
  'Physio',
  'Scout',
  'Goalkeeping coach',
  'Fitness coach',
  'Set Piece Coach',
  'Board',
  'Director of football',
  'Head of youth development',
  'Loan manager',
  'Analyst',
  'Sports scientist',
  'Technical director',
] as const;

export function preferredStaffJobFamilyIds(p: any): number[] {
  const raw = p?.preferredJobFamily ?? p?.prefJob;
  const values = Array.isArray(raw) ? raw : raw == null ? [] : [raw];
  return [...new Set(
    values
      .map(Number)
      .filter((id) => Number.isInteger(id) && id >= 0 && id < STAFF_JOB_FAMILY_LABELS.length),
  )];
}

export function preferredStaffJobFamilyLabels(p: any): string[] {
  return preferredStaffJobFamilyIds(p).map((id) => STAFF_JOB_FAMILY_LABELS[id]);
}

export function preferredJobLabel(p: any): string {
  const familyLabels = preferredStaffJobFamilyLabels(p);
  if (familyLabels.length) return familyLabels.join(' / ');
  const id = Number(p?.preferredJobId);
  if (Number.isInteger(id) && PREFERRED_JOB_LABEL[id]) return PREFERRED_JOB_LABEL[id];
  return p?.preferredJob || '';
}
export function currentJobLabel(p: any): string {
  const id = Number(p?.jobId);
  if (Number.isInteger(id) && JOB_LABEL[id]) return JOB_LABEL[id];
  if (p?.job && LEGACY_JOB_LABEL[p.job]) return LEGACY_JOB_LABEL[p.job];
  return p?.job || '';
}
export function staffRoleKeys(p: any): string[] {
  if (Array.isArray(p?._domain?.roleKeys)) return p._domain.roleKeys;
  const familyLabels = preferredStaffJobFamilyLabels(p);
  if (familyLabels.length) return familyLabels;
  const role = preferredJobLabel(p) || currentJobLabel(p);
  return role ? [role] : [];
}
export const staffRoleKey = (p: any): string => staffRoleKeys(p)[0] || '';
const NON_RECRUITABLE_JOB_IDS = new Set([4, 6, 8, 66, 70]);
const NON_RECRUITABLE_JOB_NAMES = new Set(['board', 'chairman', 'director', 'managing director', 'owner', 'president']);
export function isRecruitableStaff(p: any): boolean {
  if (p?._domain) return !!p._domain.recruitable;
  const id = Number(p?.preferredJobId ?? p?.jobId);
  if (Number.isInteger(id) && NON_RECRUITABLE_JOB_IDS.has(id)) return false;
  return !staffRoleKeys(p).some((role) => NON_RECRUITABLE_JOB_NAMES.has(String(role).trim().toLowerCase()));
}
export const jobLabel = (p: any): string =>
  preferredJobLabel(p) || currentJobLabel(p) || (p?.staffAttrs ? 'Staff member' : '–');

// ---------- tactical roles ----------
// Key attributes count double, preferred attributes count once; the result stays
// on the readable 1–20 scale.
export const ROLES = [
  {
    id: 'gk',
    pos: ['GK'],
    key: ['Handling', 'Reflexes', 'OneOnOnes', 'Positioning', 'Concentration', 'Agility'],
    pref: ['AerialReach', 'CommandOfArea', 'Communication', 'Kicking', 'Anticipation', 'Decisions', 'Bravery'],
  },
  {
    id: 'sk',
    pos: ['GK'],
    key: ['Reflexes', 'OneOnOnes', 'RushingOut', 'Handling', 'Positioning', 'Agility', 'Composure', 'Decisions'],
    pref: ['CommandOfArea', 'Communication', 'Kicking', 'FirstTouch', 'Passing', 'Anticipation', 'Concentration'],
  },
  {
    id: 'cd',
    pos: ['DC'],
    key: ['Marking', 'Tackling', 'Positioning', 'Heading', 'JumpingReach', 'Strength', 'Concentration', 'Decisions'],
    pref: ['Anticipation', 'Bravery', 'Composure', 'Aggression', 'Pace', 'Acceleration'],
  },
  {
    id: 'bpd',
    pos: ['DC'],
    key: ['Marking', 'Tackling', 'Positioning', 'Passing', 'Composure', 'Vision', 'Decisions', 'JumpingReach'],
    pref: ['Heading', 'Strength', 'FirstTouch', 'Technique', 'Anticipation', 'Concentration', 'Pace'],
  },
  {
    id: 'fb',
    pos: ['DL', 'DR'],
    key: ['Marking', 'Tackling', 'Positioning', 'Anticipation', 'Concentration', 'Stamina', 'Pace', 'WorkRate'],
    pref: ['Crossing', 'Dribbling', 'Passing', 'Decisions', 'Teamwork', 'Acceleration', 'Agility'],
  },
  {
    id: 'wb',
    pos: ['DL', 'DR', 'WBL', 'WBR'],
    key: ['Crossing', 'Dribbling', 'Tackling', 'OffTheBall', 'Stamina', 'Pace', 'Acceleration', 'WorkRate', 'Teamwork'],
    pref: ['Marking', 'FirstTouch', 'Passing', 'Technique', 'Anticipation', 'Positioning', 'Agility', 'Balance'],
  },
  {
    id: 'dm',
    pos: ['DM'],
    key: ['Tackling', 'Marking', 'Positioning', 'Anticipation', 'Concentration', 'Teamwork', 'WorkRate', 'Decisions', 'Stamina'],
    pref: ['Aggression', 'Passing', 'Composure', 'Strength', 'Bravery', 'FirstTouch'],
  },
  {
    id: 'dlp',
    pos: ['DM', 'MC'],
    key: ['Passing', 'Vision', 'FirstTouch', 'Technique', 'Composure', 'Decisions', 'Teamwork', 'OffTheBall'],
    pref: ['Anticipation', 'Positioning', 'Tackling', 'Balance', 'WorkRate', 'Flair'],
  },
  {
    id: 'bwm',
    pos: ['DM', 'MC'],
    key: ['Tackling', 'Aggression', 'WorkRate', 'Stamina', 'Teamwork', 'Anticipation', 'Marking', 'Bravery'],
    pref: ['Positioning', 'Determination', 'Concentration', 'Strength', 'Acceleration', 'Pace'],
  },
  {
    id: 'cm',
    pos: ['MC'],
    key: ['Passing', 'Tackling', 'Decisions', 'Teamwork', 'WorkRate', 'Stamina', 'FirstTouch', 'Composure'],
    pref: ['Technique', 'Vision', 'OffTheBall', 'Anticipation', 'Positioning'],
  },
  {
    id: 'b2b',
    pos: ['MC'],
    key: ['Stamina', 'WorkRate', 'Tackling', 'Passing', 'OffTheBall', 'Teamwork', 'Decisions', 'FirstTouch'],
    pref: ['Finishing', 'LongShots', 'Technique', 'Composure', 'Anticipation', 'Strength', 'Acceleration', 'Determination'],
  },
  {
    id: 'ap',
    pos: ['MC', 'AMC'],
    key: ['Passing', 'Vision', 'Technique', 'FirstTouch', 'Composure', 'Decisions', 'OffTheBall', 'Flair'],
    pref: ['Dribbling', 'Anticipation', 'Agility', 'Teamwork', 'Acceleration'],
  },
  {
    id: 'wing',
    pos: ['ML', 'MR', 'AML', 'AMR'],
    key: ['Crossing', 'Dribbling', 'Technique', 'Pace', 'Acceleration', 'Agility', 'OffTheBall'],
    pref: ['FirstTouch', 'Passing', 'Flair', 'Balance', 'Stamina', 'Anticipation'],
  },
  {
    id: 'if',
    pos: ['AML', 'AMR'],
    key: ['Dribbling', 'Finishing', 'FirstTouch', 'Technique', 'OffTheBall', 'Pace', 'Acceleration', 'Agility', 'Composure'],
    pref: ['LongShots', 'Passing', 'Flair', 'Anticipation', 'Balance', 'Vision'],
  },
  {
    id: 'am',
    pos: ['AMC'],
    key: ['OffTheBall', 'FirstTouch', 'Technique', 'Finishing', 'Composure', 'Decisions', 'Dribbling', 'Passing'],
    pref: ['LongShots', 'Vision', 'Flair', 'Anticipation', 'Acceleration', 'Agility'],
  },
  {
    id: 'af',
    pos: ['ST'],
    key: ['Finishing', 'OffTheBall', 'Composure', 'FirstTouch', 'Dribbling', 'Technique', 'Acceleration', 'Pace'],
    pref: ['Anticipation', 'Decisions', 'Agility', 'Balance', 'Flair'],
  },
  {
    id: 'poacher',
    pos: ['ST'],
    key: ['Finishing', 'OffTheBall', 'Anticipation', 'Composure', 'FirstTouch'],
    pref: ['Dribbling', 'Heading', 'Technique', 'Decisions', 'Acceleration', 'Pace'],
  },
  {
    id: 'tm',
    pos: ['ST'],
    key: ['Heading', 'JumpingReach', 'Strength', 'Bravery', 'FirstTouch', 'OffTheBall', 'Finishing', 'Balance'],
    pref: ['Aggression', 'Anticipation', 'Composure', 'Teamwork', 'Determination'],
  },
  {
    id: 'cf',
    pos: ['ST'],
    key: ['Finishing', 'FirstTouch', 'Technique', 'OffTheBall', 'Composure', 'Dribbling', 'Heading', 'Strength', 'Acceleration', 'Pace'],
    pref: ['Passing', 'Vision', 'LongShots', 'Anticipation', 'Decisions', 'Agility', 'Balance', 'JumpingReach'],
  },
] as const;

export const ROLE_LABEL: Record<string, string> = {
  gk: 'Goalkeeper',
  sk: 'Sweeper Keeper',
  cd: 'Central Defender',
  bpd: 'Ball Playing Defender',
  fb: 'Full Back',
  wb: 'Wing Back',
  dm: 'Defensive Midfielder',
  dlp: 'Deep Lying Playmaker',
  bwm: 'Ball Winning Midfielder',
  cm: 'Central Midfielder',
  b2b: 'Box to Box Midfielder',
  ap: 'Advanced Playmaker',
  wing: 'Winger',
  if: 'Inside Forward',
  am: 'Attacking Midfielder',
  af: 'Advanced Forward',
  poacher: 'Poacher',
  tm: 'Target Man',
  cf: 'Complete Forward',
};
export const roleName = (id: string): string => ROLE_LABEL[id] ?? id;
const ROLE_BY_ID: Record<string, (typeof ROLES)[number]> = Object.fromEntries(
  ROLES.map((r) => [r.id, r]),
);

export function roleScore(p: any, role: string | (typeof ROLES)[number]): number | null {
  if (p?._domain) {
    if (!p._domain.detailsReady || !p._domain.roleScores) return null;
    const id = typeof role === 'string' ? role : role.id;
    const score = p._domain.roleScores[id];
    return Number.isFinite(score) ? score : null;
  }
  if (!p.attrs) return null;
  const r = typeof role === 'string' ? ROLE_BY_ID[role] : role;
  if (!r) return null;
  let sum = 0;
  let w = 0;
  for (const k of r.key) {
    const v = p.attrs[k];
    if (v != null) {
      sum += v * 2;
      w += 2;
    }
  }
  for (const k of r.pref) {
    const v = p.attrs[k];
    if (v != null) {
      sum += v;
      w += 1;
    }
  }
  return w ? sum / w : null;
}

function rolesForPos(posArr: string[] | undefined): readonly (typeof ROLES)[number][] {
  const set = new Set(posArr || []);
  if (!set.size) return ROLES;
  const isGk = set.has('GK');
  return ROLES.filter(
    (r) => (r.pos as readonly string[]).some((x) => set.has(x)) && (r.pos as readonly string[]).includes('GK') === isGk,
  );
}

export function bestRoles(p: any, n = 5): { id: string; score: number | null }[] {
  if (p?._domain) {
    return Array.isArray(p._domain.bestRoles)
      ? p._domain.bestRoles.slice(0, Math.max(0, n))
      : [];
  }
  return rolesForPos(p.posArr)
    .map((r) => ({ id: r.id, score: roleScore(p, r) }))
    .filter((x) => x.score != null)
    .sort((a, b) => (b.score ?? 0) - (a.score ?? 0))
    .slice(0, n);
}
export const roleClass = (v: number | null): string =>
  v == null ? '' : v >= 15 ? 'g5' : v >= 13 ? 'g4' : v >= 10.5 ? 'g3' : v >= 8 ? 'g2' : 'g1';

// ---------- basic player fields ----------
export const POS_ORDER = ['GK', 'DR', 'DC', 'DL', 'WBR', 'WBL', 'DM', 'MR', 'MC', 'ML', 'AMR', 'AMC', 'AML', 'ST'];
export const POS_RANK: Record<string, number> = Object.fromEntries(POS_ORDER.map((p, i) => [p, i]));

export function getAge(p: any): number | null | undefined {
  if (p?._domain) return p._domain.age;
  if (p?.birthYear) {
    let age = state.refYear - p.birthYear;
    if (p.birthDoy && p.birthDoy > state.refDoy) age -= 1;
    return age;
  }
  return p?.age;
}

// FM27: 10 = U21, 11 = U19, 12 = U18/U17. Squad membership takes priority.
const RESERVE_TEAM_TYPES = new Set([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 30]);
export function teamGroup(p: any): string | null {
  if (p && typeof p === 'object') {
    const group = teamGroup(p.teamType);
    if (group) return group;
    if (p.isYouth === true) return 'youth';
    const cached = p._domain?.teamGroup;
    return cached === 'first' || cached === 'res' || cached === 'youth' ? cached : null;
  }
  const raw = p;
  if (raw == null || raw === '') return null;
  const tt = Number(raw);
  if (!Number.isFinite(tt)) return null;
  if (tt === 0) return 'first';
  if (RESERVE_TEAM_TYPES.has(tt)) return 'res';
  if (tt >= 11) return 'youth';
  return null;
}

// ---------- development history ----------
// CA baseline below this usually means a partial record, not a real player.
const HIST_MIN_BASE = 40;

/** CA change since the history baseline, or null when there is no usable baseline. */
export function caGrowth(p: any): number | null {
  if (p?._domain) return p._domain.growth ?? null;
  const h = state.hist;
  if (!h || !h.map) return null;
  const base = h.map.get(Number(p?.id));
  if (!base || base[0] == null || base[0] < HIST_MIN_BASE) return null;
  return (p.ca || 0) - base[0];
}

/** Previous snapshot value: the history baseline value, else the row's own value. */
export function valueBefore(p: any): number | null {
  if (p?._domain) return p._domain.valueBefore ?? null;
  const h = state.hist;
  if (h?.map) {
    const base = h.map.get(Number(p?.id));
    if (base && base[2] != null && Number.isFinite(base[2])) return Number(base[2]);
  }
  return p?.value != null && Number.isFinite(Number(p.value)) ? Number(p.value) : null;
}

export function isFree(p: any): boolean {
  if (p?._domain) return !!p._domain.free;
  return (
    !p.club &&
    !p.nationalTeam &&
    !p.nationalTeamId &&
    !(p.clubRep > 0) &&
    p.clubRep !== 0xffff
  );
}

const parseGameDate = (s: string): Date => new Date(String(s) + 'T00:00:00');
function gameNow(): Date {
  const g = state.meta.gameDate ? parseGameDate(state.meta.gameDate) : new Date();
  return new Date(state.refYear, g.getMonth(), g.getDate());
}
export function monthsUntil(expires: string | null | undefined): number | null {
  if (!expires) return null;
  const ts = +new Date(expires);
  if (Number.isNaN(ts)) return null;
  return (ts - +gameNow()) / (1000 * 60 * 60 * 24 * 30.44);
}

// ---------- staff training stars ----------
export const STAFF_TRAINING_ATTRS: Record<string, string[]> = {
  attacking: ['Attacking', 'Aanvallen'],
  defending: ['Defending', 'Verdedigen'],
  fitness: ['Fitness', 'Fitheid'],
  possession: ['Mental', 'BallControl', 'Possession', 'Balbezit'],
  technical: ['Technical', 'Technisch'],
  tactical: ['Tactical', 'Tactisch'],
  setPieces: ['SetPieces', 'Set Pieces', 'Standaardsituaties'],
  tacticalKnowledge: ['TacticalKnowledge', 'Tactical Knowledge', 'Tactische_kennis'],
  determination: ['Determination', 'Vastberadenheid'],
  discipline: ['LevelOfDiscipline', 'Level of Discipline', 'Discipline'],
  motivating: ['Motivating', 'Motiveren'],
  gkDistribution: ['GKDistribution', 'KV_distributie'],
  gkHandling: ['GKHandling', 'KV_vangen'],
  gkShotStopping: ['GKShotStopping', 'KV_reflexen'],
};
export const STAFF_TRAINING_CATEGORIES = [
  { key: 'coachAttTac', main: 'attacking', secondary: 'tactical' },
  { key: 'coachAttTech', main: 'attacking', secondary: 'technical' },
  { key: 'coachDefTac', main: 'defending', secondary: 'tactical' },
  { key: 'coachDefTech', main: 'defending', secondary: 'technical' },
  { key: 'coachPossTac', main: 'possession', secondary: 'tactical' },
  { key: 'coachPossTech', main: 'possession', secondary: 'technical' },
  { key: 'coachFitStrength', main: 'fitness', single: true },
  { key: 'coachFitQuickness', main: 'fitness', single: true },
  { key: 'coachGkStop', main: 'gkShotStopping', single: true },
  { key: 'coachGkHandleDist', main: 'gkHandling', secondary: 'gkDistribution' },
  { key: 'coachSetPieces', main: 'setPieces', secondary: 'tacticalKnowledge' },
] as const;
type TrainingCategoryInput = { key: string; main: string; secondary?: string; single?: boolean };

function staffTrainingAttr(p: any, key: string): number | null {
  const attrs = p?.staffAttrs;
  if (!attrs) return null;
  for (const name of STAFF_TRAINING_ATTRS[key] || []) {
    const value = attrs[name];
    if (Number.isFinite(value) && value > 0) return value;
  }
  return null;
}

/** Estimated FM27 base stars (before workload) for one coaching category. */
export function staffTrainingStars(
  s: any,
  category: string | TrainingCategoryInput = STAFF_TRAINING_CATEGORIES[0],
): number | null {
  const categoryKey = typeof category === 'string' ? category : category.key;
  if (s?._domain?.trainingStars) {
    const value = s._domain.trainingStars[categoryKey];
    return Number.isFinite(value) ? value : null;
  }
  if (!s?.staffAttrs) return null;
  const cat: TrainingCategoryInput =
    typeof category === 'string'
      ? STAFF_TRAINING_CATEGORIES.find((c) => c.key === category) || STAFF_TRAINING_CATEGORIES[0]
      : category;
  const cache = (s._staffTrainingStars ||= {} as Record<string, number | null>);
  if (cache[cat.key] !== undefined) return cache[cat.key];
  const main = staffTrainingAttr(s, cat.main);
  const secondary = 'secondary' in cat ? staffTrainingAttr(s, cat.secondary as string) : null;
  const determination = staffTrainingAttr(s, 'determination');
  const discipline = staffTrainingAttr(s, 'discipline');
  const motivating = staffTrainingAttr(s, 'motivating');
  if (
    [main, determination, discipline, motivating].some((v) => !Number.isFinite(v)) ||
    ('secondary' in cat && !Number.isFinite(secondary))
  )
    return (cache[cat.key] = null);
  const ddm = (determination ?? 0) + (discipline ?? 0) + (motivating ?? 0);
  const score = 'single' in cat
    ? 9 * (main ?? 0) + 2 * ddm
    : 6 * (main ?? 0) + 3 * (secondary ?? 0) + 2 * ddm;
  return (cache[cat.key] = Math.min(5, Math.max(0.5, Math.ceil(score / 30) / 2)));
}

// ---------- potential projection ----------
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
// Average attributes at CA 80/110/140/170 per position group. Projection adds
// the position-specific PA-to-CA profile difference to current attributes.
const POS_ATTR_PROFILE: Record<string, Record<string, number[]>> = {
  ALL: {
    Crossing: [7.5, 9.5, 10.7, 12],
    Dribbling: [8.2, 10.5, 12.1, 14.2],
    Finishing: [7.4, 8.9, 10, 11.8],
    Heading: [8.3, 9.8, 10.7, 11.7],
    LongShots: [6.7, 9.1, 10.5, 11.9],
    Marking: [7.9, 9.3, 10.3, 11.2],
    OffTheBall: [8.8, 11, 12.3, 13.9],
    Passing: [9.3, 11.3, 12.8, 14.8],
    PenaltyTaking: [5, 8.1, 10, 11.2],
    Tackling: [8.5, 9.6, 10.8, 11.6],
    Vision: [8.3, 10.7, 12.4, 14.5],
    Handling: [2.1, 2.1, 2.1, 2.1],
    AerialReach: [2.1, 2.1, 2.1, 2],
    CommandOfArea: [2.1, 2.1, 2.1, 2.1],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2.1, 2],
    Throwing: [2.1, 2.1, 2.1, 2],
    Anticipation: [9.4, 11.6, 13.3, 15.1],
    Decisions: [10.9, 11.5, 12.6, 14.4],
    OneOnOnes: [2.1, 2.1, 2.1, 2.1],
    Positioning: [8.3, 9.9, 11.1, 12],
    Reflexes: [2.1, 2.1, 2.1, 2.1],
    FirstTouch: [10.1, 11.6, 13, 15.1],
    Technique: [9.9, 11.8, 13.3, 15.2],
    Flair: [8.9, 10.3, 11.9, 13.8],
    Corners: [5.5, 7.8, 8.9, 9.6],
    Teamwork: [9.1, 11.7, 13.2, 14.4],
    WorkRate: [10.1, 12.2, 13.7, 14.9],
    LongThrows: [4.7, 6.9, 7.8, 7.7],
    Eccentricity: [2.1, 2.1, 2.1, 2.1],
    RushingOut: [2.1, 2.1, 2.1, 2.1],
    Punching: [2.1, 2.1, 2.1, 2],
    Acceleration: [11.7, 12.3, 13.4, 14.7],
    FreeKicks: [5.4, 7.8, 9.1, 10.2],
    Strength: [8, 10.5, 11.9, 13.5],
    Stamina: [10, 11.9, 13.6, 14.9],
    Pace: [11.7, 12.3, 13.5, 14.9],
    JumpingReach: [9.5, 10.6, 11.2, 12],
    Leadership: [8.1, 9.2, 10.2, 11.8],
    Balance: [9.5, 11.4, 12.9, 14.7],
    Bravery: [8.8, 11.2, 12.8, 13.7],
    Aggression: [10.4, 11.3, 12.4, 13.3],
    Agility: [11.2, 11.9, 13.2, 14.8],
    NaturalFitness: [12.1, 12.5, 13.4, 14.8],
    Determination: [11.1, 12.4, 13.8, 15.5],
    Composure: [8.6, 11.1, 12.7, 14.9],
    Concentration: [8.3, 10.7, 12.3, 13.9],
  },
  AMC: {
    Crossing: [8, 10.5, 11.9, 13.2],
    Dribbling: [10, 12.1, 13.7, 15.7],
    Finishing: [9.6, 10.5, 11.9, 13.8],
    Heading: [6.5, 7.9, 8.6, 9.6],
    LongShots: [8.4, 10.7, 12.2, 13.8],
    Marking: [5.8, 7, 7.9, 8.8],
    OffTheBall: [10.3, 12.1, 13.5, 15.1],
    Passing: [10.6, 12.3, 13.8, 15.5],
    PenaltyTaking: [5.9, 9.3, 11.7, 12.6],
    Tackling: [6.2, 7.4, 8.4, 9.1],
    Vision: [10.6, 12.4, 13.9, 15.9],
    Handling: [2.1, 2.1, 2.1, 2.1],
    AerialReach: [2.1, 2.1, 2.1, 2],
    CommandOfArea: [2.1, 2.1, 2.1, 2.2],
    Communication: [2.1, 2.1, 2.1, 2.3],
    Kicking: [2.1, 2.1, 2.1, 1.9],
    Throwing: [2.1, 2.1, 2.2, 2.1],
    Anticipation: [9.1, 11.3, 13, 14.8],
    Decisions: [10.9, 11.6, 12.8, 14.4],
    OneOnOnes: [2.1, 2.1, 2.1, 2],
    Positioning: [6.7, 8.2, 9.2, 9.9],
    Reflexes: [2.1, 2.1, 2.1, 2.1],
    FirstTouch: [11.5, 12.6, 14.2, 16.1],
    Technique: [11.7, 13.1, 14.8, 16.4],
    Flair: [11.9, 13, 14.4, 15.6],
    Corners: [6.7, 9.9, 11.8, 12.5],
    Teamwork: [9.2, 11.3, 12.7, 14.1],
    WorkRate: [10.2, 11.7, 13.1, 14.6],
    LongThrows: [4, 5.4, 5.9, 6.5],
    Eccentricity: [2.1, 2.1, 2.1, 2.1],
    RushingOut: [2.1, 2.1, 2.1, 1.9],
    Punching: [2.1, 2.1, 2.1, 1.9],
    Acceleration: [12, 12.3, 13.3, 14.3],
    FreeKicks: [6.6, 9.8, 11.6, 12.7],
    Strength: [6.7, 8.8, 10, 11.9],
    Stamina: [9.7, 11.4, 13, 14.6],
    Pace: [11.7, 12, 13, 14.3],
    JumpingReach: [8, 8.6, 8.9, 9.8],
    Leadership: [8.1, 8.7, 9.7, 10.9],
    Balance: [9.1, 11.1, 12.8, 14.6],
    Bravery: [7.5, 9.8, 11.2, 12.1],
    Aggression: [9.7, 10.1, 11, 12.1],
    Agility: [11.5, 12.5, 14, 15.6],
    NaturalFitness: [12, 12.2, 13, 14.1],
    Determination: [10.8, 12.2, 13.4, 15.4],
    Composure: [9.5, 11.5, 13, 15.1],
    Concentration: [7.5, 10, 11.6, 13.3],
  },
  DC: {
    Crossing: [5.1, 7.2, 8.4, 8.9],
    Dribbling: [4.8, 7.8, 9.8, 11.3],
    Finishing: [4, 6.1, 7, 8],
    Heading: [11, 12.7, 14, 15.4],
    LongShots: [4.6, 6.8, 7.7, 8.3],
    Marking: [11.7, 12.6, 13.9, 15.4],
    OffTheBall: [5.8, 8.3, 9.5, 9.8],
    Passing: [7.5, 10.6, 12.4, 14.1],
    PenaltyTaking: [3.9, 6.2, 7.6, 8.4],
    Tackling: [11.6, 12.7, 14, 15.6],
    Vision: [6.3, 9.5, 11.3, 13.2],
    Handling: [2.1, 2.1, 2.1, 2.1],
    AerialReach: [2.1, 2.1, 2.1, 1.9],
    CommandOfArea: [2.1, 2.1, 2.1, 2.1],
    Communication: [2.1, 2.1, 2.1, 2],
    Kicking: [2.1, 2.1, 2.1, 2.1],
    Throwing: [2.1, 2.1, 2.2, 2.1],
    Anticipation: [10, 12, 13.8, 15.8],
    Decisions: [11.6, 11.7, 12.7, 14.6],
    OneOnOnes: [2.1, 2.1, 2.1, 1.9],
    Positioning: [11.6, 12.6, 13.8, 15.5],
    Reflexes: [2.1, 2.1, 2, 2],
    FirstTouch: [7.5, 10.2, 11.7, 13.4],
    Technique: [6.9, 10, 11.8, 13.5],
    Flair: [5.8, 7.1, 8.6, 9.8],
    Corners: [3.6, 5.1, 5.4, 5.2],
    Teamwork: [8.3, 11.8, 13.6, 14.7],
    WorkRate: [9, 12, 13.8, 15.1],
    LongThrows: [4.8, 7.9, 9.4, 9.7],
    Eccentricity: [2.1, 2.1, 2.2, 2],
    RushingOut: [2.1, 2.1, 2.2, 2.3],
    Punching: [2.1, 2.1, 2.1, 1.9],
    Acceleration: [10.6, 11.3, 12.5, 13.8],
    FreeKicks: [4.1, 5.6, 6.3, 6.6],
    Strength: [9.7, 12.4, 14.1, 15.8],
    Stamina: [9.3, 11.8, 13.5, 14.5],
    Pace: [10.9, 11.8, 13.4, 14.9],
    JumpingReach: [12.1, 13.5, 14.4, 15.6],
    Leadership: [8.6, 10.6, 12, 13.7],
    Balance: [9.4, 11.6, 13.2, 14.2],
    Bravery: [10.7, 12.7, 14.2, 15.6],
    Aggression: [11.3, 12.4, 13.6, 14.4],
    Agility: [10.2, 10.7, 11.8, 13.1],
    NaturalFitness: [12.1, 12.6, 13.3, 14.7],
    Determination: [11.2, 12.6, 14.1, 15.9],
    Composure: [7.5, 10.8, 12.7, 14.9],
    Concentration: [9.7, 11.6, 13.2, 14.8],
  },
  DM: {
    Crossing: [6, 8.7, 10.2, 11.7],
    Dribbling: [6.5, 9.7, 11.6, 13.8],
    Finishing: [6, 7.8, 9, 10.6],
    Heading: [7.5, 9.7, 10.4, 11.5],
    LongShots: [7.9, 9.7, 11.1, 12.3],
    Marking: [9.4, 11, 12, 12.8],
    OffTheBall: [8, 10.4, 12, 14.2],
    Passing: [10.8, 12.4, 13.9, 16],
    PenaltyTaking: [4.8, 8.1, 10, 10.8],
    Tackling: [11.2, 11.9, 13.1, 14],
    Vision: [9.9, 11.7, 13.3, 15.5],
    Handling: [2.1, 2.1, 2, 2],
    AerialReach: [2.1, 2.1, 2.1, 2.1],
    CommandOfArea: [2.1, 2.1, 2, 2.4],
    Communication: [2.1, 2.1, 2.1, 2.3],
    Kicking: [2.1, 2.1, 2.1, 1.9],
    Throwing: [2.1, 2.1, 2.1, 1.9],
    Anticipation: [9.9, 12.1, 13.8, 15.8],
    Decisions: [11.9, 12.1, 13.2, 15],
    OneOnOnes: [2.1, 2.1, 2.1, 2.3],
    Positioning: [10.3, 11.9, 13.3, 14.3],
    Reflexes: [2.1, 2.1, 2.1, 2],
    FirstTouch: [10.9, 12.1, 13.4, 15.4],
    Technique: [10.4, 12, 13.5, 15.5],
    Flair: [6.8, 9.3, 11.1, 13.6],
    Corners: [5.5, 8, 9.6, 9.7],
    Teamwork: [10.2, 12.9, 14.6, 15.5],
    WorkRate: [11.6, 13.2, 14.7, 15.8],
    LongThrows: [4.2, 6.3, 7.2, 6.9],
    Eccentricity: [2.1, 2.1, 2.1, 2.1],
    RushingOut: [2.1, 2.1, 2.2, 2.1],
    Punching: [2.1, 2.1, 2.1, 1.9],
    Acceleration: [10.8, 11.4, 12.4, 13.6],
    FreeKicks: [6, 8.3, 9.7, 10.1],
    Strength: [8.4, 10.9, 12.3, 13.8],
    Stamina: [10.2, 12.5, 14.4, 16.1],
    Pace: [10.9, 11.5, 12.6, 13.7],
    JumpingReach: [9.6, 10.7, 11, 11.8],
    Leadership: [8.6, 10.4, 11.6, 12.4],
    Balance: [9.7, 11.7, 13.2, 14.9],
    Bravery: [9.5, 12, 13.5, 14.1],
    Aggression: [10.9, 12.2, 13.3, 14.1],
    Agility: [10.4, 11.4, 12.7, 14.4],
    NaturalFitness: [12.2, 12.7, 13.9, 15.1],
    Determination: [11.2, 12.8, 14.2, 15.5],
    Composure: [8.6, 11.5, 13.2, 15.4],
    Concentration: [9.3, 11.6, 13.4, 14.7],
  },
  FB: {
    Crossing: [9.9, 11.3, 12.6, 13.9],
    Dribbling: [7.6, 10.3, 12, 13.4],
    Finishing: [4.9, 7.1, 8.4, 9.9],
    Heading: [7.6, 9.3, 10.1, 11],
    LongShots: [5.4, 8.1, 9.4, 10.8],
    Marking: [9.3, 10.9, 12, 12.7],
    OffTheBall: [7.8, 10.8, 12.5, 14.2],
    Passing: [8.8, 11, 12.4, 14.5],
    PenaltyTaking: [4.3, 6.9, 8.4, 9.3],
    Tackling: [10.7, 11.6, 12.8, 13.3],
    Vision: [7.8, 10.1, 11.7, 13.8],
    Handling: [2.1, 2.1, 2.1, 1.9],
    AerialReach: [2.1, 2.1, 2.1, 2.2],
    CommandOfArea: [2.1, 2.1, 2.2, 1.8],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2, 1.8],
    Throwing: [2.1, 2.1, 2.1, 1.9],
    Anticipation: [9.3, 11.4, 12.9, 14.8],
    Decisions: [11.1, 11.4, 12.4, 14.3],
    OneOnOnes: [2.1, 2.1, 2.1, 2],
    Positioning: [9.4, 11.2, 12.4, 13.9],
    Reflexes: [2.1, 2.1, 2.1, 2.2],
    FirstTouch: [9.3, 11, 12.5, 14.3],
    Technique: [9.2, 11.2, 12.7, 14.4],
    Flair: [7.4, 9.3, 11.1, 12.7],
    Corners: [5.4, 8, 9.1, 9.4],
    Teamwork: [10, 12.2, 13.6, 14.7],
    WorkRate: [10.3, 12.7, 14.2, 15.1],
    LongThrows: [6.5, 9.8, 11.2, 11.1],
    Eccentricity: [2.1, 2.1, 2.2, 2.1],
    RushingOut: [2.1, 2.1, 2.2, 2.4],
    Punching: [2.1, 2.1, 2.1, 2.1],
    Acceleration: [12.4, 12.8, 14, 15.4],
    FreeKicks: [4.3, 7.1, 8.5, 9.5],
    Strength: [8, 10.2, 11.7, 13.5],
    Stamina: [10.9, 12.4, 14.1, 15.2],
    Pace: [12.2, 12.7, 14.1, 15.5],
    JumpingReach: [9.2, 9.9, 10.7, 11.6],
    Leadership: [8.3, 9, 10, 11.3],
    Balance: [9.8, 11.3, 12.7, 14.5],
    Bravery: [9.9, 11.6, 13.2, 14],
    Aggression: [10.5, 11.5, 12.8, 14],
    Agility: [11.8, 12.2, 13.3, 14.9],
    NaturalFitness: [12.2, 12.7, 13.7, 15.1],
    Determination: [11.1, 12.4, 13.9, 15.6],
    Composure: [7.8, 10.5, 12.2, 14.4],
    Concentration: [9.7, 11.2, 12.6, 14.1],
  },
  GK: {
    Crossing: [2.1, 2.3, 2.3, 2.3],
    Dribbling: [2.1, 2.4, 2.8, 3.7],
    Finishing: [2, 2.1, 2.1, 2.2],
    Heading: [4.3, 5.3, 5.4, 7.3],
    LongShots: [2.1, 2.5, 2.7, 2.5],
    Marking: [2.1, 2.3, 2.4, 1.8],
    OffTheBall: [2.4, 3.4, 4.1, 3.9],
    Passing: [8.2, 10.1, 11.3, 12.6],
    PenaltyTaking: [2.4, 2.8, 3.5, 4.8],
    Tackling: [2.1, 2.5, 2.6, 3],
    Vision: [6.6, 9, 10.5, 12],
    Handling: [11.5, 12.3, 13.4, 15.1],
    AerialReach: [11.4, 13.2, 14.1, 15.4],
    CommandOfArea: [9.6, 11.5, 12.9, 14.6],
    Communication: [9, 11.4, 12.8, 14.6],
    Kicking: [9.9, 11.6, 13, 14],
    Throwing: [8.7, 11.6, 13.2, 14.3],
    Anticipation: [8.8, 11.5, 13, 14.5],
    Decisions: [11.7, 11.5, 12.4, 13.9],
    OneOnOnes: [9.9, 12.6, 14.4, 16.6],
    Positioning: [9.7, 12.1, 13.3, 15.1],
    Reflexes: [12, 13.3, 15.2, 17.1],
    FirstTouch: [4.3, 7.6, 9.7, 11.9],
    Technique: [4.9, 8.1, 9.9, 12],
    Flair: [2.5, 4.4, 5.7, 8.2],
    Corners: [3.2, 3.7, 4.1, 4.7],
    Teamwork: [7.7, 10.8, 12.2, 12.9],
    WorkRate: [6.8, 10.3, 11.9, 13.4],
    LongThrows: [2.1, 2.6, 2.9, 3],
    Eccentricity: [6.5, 8, 8.9, 9.3],
    RushingOut: [9.5, 10.7, 12, 13.2],
    Punching: [9.3, 10.3, 11, 10.6],
    Acceleration: [9.4, 9.7, 10.3, 11.1],
    FreeKicks: [4.3, 4.9, 5.2, 5.4],
    Strength: [7.4, 10.8, 12.4, 13.4],
    Stamina: [5.7, 9.4, 11.3, 12.2],
    Pace: [8.9, 9.6, 10.3, 11.3],
    JumpingReach: [12.7, 14.1, 14.9, 15.6],
    Leadership: [8, 9.9, 11.4, 13],
    Balance: [8.3, 10.8, 12, 12.4],
    Bravery: [11.5, 12.2, 13.2, 14.1],
    Aggression: [9.2, 9.5, 10.1, 11.7],
    Agility: [10.7, 12, 13.3, 15],
    NaturalFitness: [11.7, 12.2, 13.1, 13.6],
    Determination: [11.1, 12.3, 13.6, 15.5],
    Composure: [7.2, 10.7, 12.6, 14.3],
    Concentration: [10.2, 11.6, 12.9, 14.5],
  },
  MC: {
    Crossing: [6.7, 9.5, 10.9, 12.2],
    Dribbling: [7.6, 10.6, 12.3, 14.3],
    Finishing: [7.2, 8.8, 10.1, 11.8],
    Heading: [6.6, 8.7, 9.6, 10.9],
    LongShots: [8.4, 10.3, 11.6, 13],
    Marking: [8.3, 9.7, 10.7, 11.8],
    OffTheBall: [9.1, 11.3, 12.7, 14.7],
    Passing: [11.4, 12.7, 14, 15.9],
    PenaltyTaking: [5.1, 8.6, 10.7, 11.5],
    Tackling: [9.1, 10.5, 11.6, 12.6],
    Vision: [10.8, 12.2, 13.6, 15.7],
    Handling: [2.1, 2.1, 2.1, 2.1],
    AerialReach: [2.1, 2.1, 2.1, 2.1],
    CommandOfArea: [2.1, 2.1, 2.1, 2.2],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2.1, 1.9],
    Throwing: [2.1, 2.1, 2.2, 1.9],
    Anticipation: [9.4, 11.9, 13.5, 15.3],
    Decisions: [11.5, 12, 13.1, 14.9],
    OneOnOnes: [2.1, 2.1, 2.1, 2.2],
    Positioning: [8.7, 10.8, 12.1, 13.2],
    Reflexes: [2.1, 2.1, 2.1, 2],
    FirstTouch: [11.6, 12.4, 13.7, 15.6],
    Technique: [11.2, 12.6, 14, 15.8],
    Flair: [8.8, 10.7, 12.4, 14.4],
    Corners: [6.1, 9, 10.6, 11],
    Teamwork: [9.9, 12.5, 14.1, 15.3],
    WorkRate: [11.4, 12.9, 14.2, 15.6],
    LongThrows: [4.1, 6, 6.8, 7],
    Eccentricity: [2.1, 2.1, 2.1, 2.1],
    RushingOut: [2.1, 2.1, 2.2, 2.2],
    Punching: [2.1, 2.1, 2.1, 1.9],
    Acceleration: [11.3, 11.7, 12.6, 13.8],
    FreeKicks: [6.2, 9, 10.5, 11.4],
    Strength: [7.7, 10.1, 11.5, 13.1],
    Stamina: [10.3, 12.2, 14.1, 15.8],
    Pace: [11.3, 11.7, 12.7, 13.9],
    JumpingReach: [8.8, 9.7, 10.3, 11.2],
    Leadership: [8.4, 9.9, 11, 12.1],
    Balance: [9.4, 11.5, 13, 14.5],
    Bravery: [8.3, 11.2, 12.8, 13.8],
    Aggression: [10.6, 11.6, 12.6, 13.8],
    Agility: [11, 11.9, 13.1, 14.7],
    NaturalFitness: [12.2, 12.5, 13.6, 15],
    Determination: [11.2, 12.6, 13.9, 15.7],
    Composure: [8.9, 11.6, 13.2, 15.3],
    Concentration: [8.7, 11.1, 12.8, 14.4],
  },
  ST: {
    Crossing: [6.5, 8.7, 9.7, 11.4],
    Dribbling: [10.6, 11.3, 12.4, 14.9],
    Finishing: [11.8, 12.4, 13.9, 15.5],
    Heading: [10.5, 11.5, 12.7, 12.5],
    LongShots: [7, 9.8, 11.4, 13],
    Marking: [4.8, 6.2, 6.9, 7.6],
    OffTheBall: [11.3, 12.7, 14.1, 15.7],
    Passing: [8.2, 10.4, 11.8, 13.8],
    PenaltyTaking: [6.4, 10.2, 12.6, 14.5],
    Tackling: [4.1, 6, 6.9, 7.5],
    Vision: [7.4, 10.1, 11.8, 13.9],
    Handling: [2.1, 2.1, 2.1, 2],
    AerialReach: [2.1, 2.1, 2.1, 2],
    CommandOfArea: [2.1, 2.1, 2.1, 2.1],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2.1, 2.1],
    Throwing: [2.1, 2.1, 2.1, 1.9],
    Anticipation: [9.8, 11.8, 13.4, 15.2],
    Decisions: [10, 11.2, 12.4, 14.1],
    OneOnOnes: [2.1, 2.1, 2.2, 2.3],
    Positioning: [5.7, 7.4, 7.9, 8.1],
    Reflexes: [2.1, 2.1, 2.1, 1.9],
    FirstTouch: [11, 11.8, 13, 15.2],
    Technique: [10.5, 11.9, 13.4, 15.4],
    Flair: [11, 11.5, 12.9, 15.2],
    Corners: [5.3, 7, 7.6, 8.9],
    Teamwork: [8.2, 11, 12.6, 13.9],
    WorkRate: [9.1, 12, 13.5, 14.4],
    LongThrows: [3.7, 5.5, 6.1, 6.4],
    Eccentricity: [2.1, 2.1, 2.1, 2.4],
    RushingOut: [2.1, 2.1, 2.1, 1.8],
    Punching: [2.1, 2.1, 2, 2.2],
    Acceleration: [12, 12.5, 13.6, 15.5],
    FreeKicks: [5.5, 7.7, 8.9, 10.4],
    Strength: [8.5, 11.4, 13, 13.8],
    Stamina: [9.7, 11.6, 13.2, 14.3],
    Pace: [11.8, 12.7, 13.8, 15.6],
    JumpingReach: [10, 11.8, 12.5, 12.5],
    Leadership: [7.8, 8.4, 9.3, 11],
    Balance: [9.5, 11.7, 13.1, 14.9],
    Bravery: [7.8, 11, 12.8, 13.2],
    Aggression: [9.8, 10.9, 12.2, 12.8],
    Agility: [11.1, 11.8, 13, 15.2],
    NaturalFitness: [12.1, 12.3, 13.2, 14.9],
    Determination: [11, 12.4, 14, 15.3],
    Composure: [10.2, 11.6, 13, 14.9],
    Concentration: [6.9, 10.1, 11.8, 13.1],
  },
  W: {
    Crossing: [10, 11.1, 12.2, 13.9],
    Dribbling: [10.7, 12.4, 14, 16.4],
    Finishing: [9, 10.3, 11.6, 14.1],
    Heading: [6.4, 7.9, 8.4, 9.2],
    LongShots: [7.1, 10, 11.6, 13.1],
    Marking: [5.4, 6.7, 7.5, 8],
    OffTheBall: [10.2, 12, 13.3, 15.3],
    Passing: [9.8, 11.3, 12.5, 14.6],
    PenaltyTaking: [5.4, 8.8, 10.8, 12.4],
    Tackling: [5.5, 6.9, 7.7, 7.8],
    Vision: [8.4, 10.9, 12.6, 14.9],
    Handling: [2.1, 2.1, 2, 2.3],
    AerialReach: [2.1, 2.1, 2.1, 2],
    CommandOfArea: [2.1, 2.1, 2.1, 1.9],
    Communication: [2.1, 2.1, 2.1, 2.2],
    Kicking: [2.1, 2.1, 2.1, 2],
    Throwing: [2.1, 2.1, 2.1, 2.1],
    Anticipation: [8.7, 11, 12.5, 14.3],
    Decisions: [9.7, 10.8, 12, 14],
    OneOnOnes: [2.1, 2.1, 2.1, 2.2],
    Positioning: [5.8, 7.5, 8.4, 8.7],
    Reflexes: [2.1, 2.1, 2.1, 2],
    FirstTouch: [10.8, 12, 13.4, 15.8],
    Technique: [11, 12.5, 14.1, 16.2],
    Flair: [11.5, 12.7, 14.2, 16],
    Corners: [6.8, 9.3, 10.8, 12.3],
    Teamwork: [9, 10.7, 12, 13.2],
    WorkRate: [10.1, 11.6, 12.9, 14.1],
    LongThrows: [4.7, 6.2, 6.6, 6.2],
    Eccentricity: [2.1, 2.1, 2.1, 2.2],
    RushingOut: [2.1, 2.1, 2.1, 1.8],
    Punching: [2.1, 2.1, 2.1, 2],
    Acceleration: [12.5, 13.2, 14.5, 15.7],
    FreeKicks: [6.1, 8.8, 10.4, 11.8],
    Strength: [6.6, 8.9, 10.1, 11.6],
    Stamina: [10, 11.4, 12.9, 14.1],
    Pace: [12.3, 12.9, 14.1, 15.2],
    JumpingReach: [7.9, 8.6, 8.9, 9.6],
    Leadership: [7.7, 7.8, 8.5, 10.4],
    Balance: [9.5, 11.1, 12.6, 14.7],
    Bravery: [7.5, 9.8, 11.3, 12],
    Aggression: [9.6, 10.1, 11.1, 11.6],
    Agility: [12.2, 12.9, 14.4, 16.2],
    NaturalFitness: [12, 12.2, 13.1, 14.4],
    Determination: [11.1, 12.1, 13.4, 15.2],
    Composure: [8.4, 10.7, 12.3, 14.5],
    Concentration: [6.9, 9.6, 11.1, 12.9],
  },
};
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
  const positions = hasPositionProficiency(p) ? Object.keys(p.posProficiency) : p.posArr || [];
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

/**
 * Project current attributes toward PA. `years` scales the gap: 3 (the default)
 * is the full potential, 1 is roughly one season. Hidden attributes are never
 * projected.
 */
export function projectAttrs(p: any, years?: number): Record<string, number> | null {
  if (p?._domain && (years == null || years === 3)) {
    return p._domain.projectedAttrs ?? null;
  }
  if (!p.pa || !p.ca || p.pa <= p.ca || !p.attrs) return null;
  const age = getAge(p);
  const physF = age == null || age <= 23 ? 1 : physGrowthFactor(age);
  const groups = posGroupsOf(p);
  const scale = years == null ? 1 : Math.max(0, Math.min(1.5, years / 3));
  const proj: Record<string, number> = {};
  for (const k of Object.keys(p.attrs)) {
    if (HIDDEN_ATTRS.has(k)) continue;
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
    proj[k] = Math.min(20, Math.round(p.attrs[k] + d * scale));
  }
  return proj;
}

// ---------- meta score ----------
// Direct points-contribution engine: Σ (attr − baseline) × coeff + proficiency term.
const _OUTFIELD_W: Record<string, number> = {
  Pace: 64,
  Acceleration: 64,
  Stamina: 19,
  JumpingReach: 16,
  Balance: 13,
  Strength: 10,
  Agility: 8,
  NaturalFitness: 2,
  Anticipation: 18,
  WorkRate: 12,
  Concentration: 9,
  Determination: 6,
  Decisions: 1,
  Composure: 1,
  Dribbling: 19,
  Finishing: 8,
  LongShots: 6,
  Heading: 5,
  Crossing: 4,
  FirstTouch: 3,
  Passing: 2,
  Technique: 1,
  Tackling: 1,
  Consistency: 10,
  Corners: 0.5,
  FreeKicks: 0.5,
};
export const BUILTIN_PRESET: Record<string, any> = {
  name: 'LazyFM27 Direct',
  baseline: 8,
  proficiency_baseline: 20,
  group_scale: { GK: 1, DC: 10, FB: 10, DM: 10, MC: 10, WM: 10, AM: 10, ST: 10 },
  proficiency_test: { points: 6, range: 5 },
  attr_test_ranges: { JumpingReach: 9 },
  position_weights: {
    GK: {
      Reflexes: 14.4,
      Agility: 10.8,
      Acceleration: 3.6,
      OneOnOnes: 0.54,
      AerialReach: 0.18,
      CommandOfArea: 0.18,
      Communication: 0.18,
      Handling: 0.18,
      Anticipation: 0.18,
      Concentration: 0.18,
      Positioning: 0.18,
    },
    DC: _OUTFIELD_W,
    FB: _OUTFIELD_W,
    DM: _OUTFIELD_W,
    MC: _OUTFIELD_W,
    WM: _OUTFIELD_W,
    AM: _OUTFIELD_W,
    ST: _OUTFIELD_W,
  },
  player_fields: {},
};
export const POS_TO_META_GROUP: Record<string, string> = {
  GK: 'GK',
  DC: 'DC',
  DL: 'FB',
  DR: 'FB',
  WBL: 'FB',
  WBR: 'FB',
  DM: 'DM',
  MC: 'MC',
  ML: 'WM',
  MR: 'WM',
  AML: 'AM',
  AMR: 'AM',
  AMC: 'AM',
  ST: 'ST',
};
// Keep this list in the same pitch order as superscout24. Only positions with
// a meta group are valid for the "show meta for position" selector.
export const META_POSITIONS = POS_ORDER.filter((pos) => POS_TO_META_GROUP[pos]);
export function normalizeMetaPosition(value: unknown): string | null {
  const pos = String(value ?? '').trim();
  return pos && META_POSITIONS.includes(pos) ? pos : null;
}
const META_GROUP_LABEL: Record<string, string> = {
  AMC: 'AMC',
  WB: 'WB',
  GK: 'GK',
  DC: 'DC',
  FB: 'FB',
  DM: 'DM',
  MC: 'MC',
  WM: 'WM',
  AM: 'AM',
  ST: 'ST',
};

interface Preset {
  name: string;
  baseline: number;
  profBaseline: number;
  coeffs: Record<string, Record<string, number | { from: number; to: number; coeff: number }[]>>;
  coeff_prof: Record<string, number | { from: number; to: number; coeff: number }[]>;
  synergies: Record<string, any[]>;
  thresholds: Record<string, number[]>;
  maxScores: Record<string, number>;
  maxScore: number;
  playerFields: Record<string, string>;
  ignoreZeroAttributes: boolean;
}

let META_PRESET: Preset | null = null;
export let metaRevision = 0;

function getPreset(): Preset {
  if (!META_PRESET) applyMetaPreset(matchLab);
  return META_PRESET as Preset;
}

export function hasPositionProficiency(p: any): boolean {
  if (p._hasPosProf === undefined) {
    p._hasPosProf = !!(p.posProficiency && Object.keys(p.posProficiency).length);
  }
  return p._hasPosProf;
}

function metaSynergyContribution(synergy: any, getAttrValue: (k: string) => number | null): number {
  const attrs = synergy.attributes || [];
  if (attrs.length !== 2) return 0;
  const [first, second] = attrs.map(getAttrValue);
  if (first == null || second == null) return 0;
  const from = synergy.from ?? 12;
  const to = synergy.to ?? 16;
  if (to <= from) return 0;
  const progress = (value: number) => Math.max(0, Math.min(1, (value - from) / (to - from)));
  return Math.max(0, synergy.points || 0) * Math.min(progress(first), progress(second));
}

/** Install a parsed preset; per-player meta caches are dropped. */
export function applyMetaPreset(data: any): void {
  if (data?.baseline == null) throw new Error('Meta preset missing baseline.');
  const W = data.position_weights || {};
  const baseline = data.baseline;
  const profBaseline = data.proficiency_baseline ?? 20;
  const groupScale = data.group_scale || {};
  const profTest = data.proficiency_test || { points: 6, range: 5 };
  if (profTest.from != null && profTest.to != null)
    profTest.range = Math.max(1, Math.abs(profTest.to - profTest.from));
  const attrTestRanges = data.attr_test_ranges || {};
  const synergies = data.synergies || {};
  const defaultRange = 20 - baseline;

  const coeffs: Preset['coeffs'] = {};
  const coeff_prof: Preset['coeff_prof'] = {};
  const thresholds: Record<string, number[]> = {};
  const maxScores: Record<string, number> = {};

  for (const [g, Wg] of Object.entries(W as Record<string, Record<string, any>>)) {
    const scale = groupScale[g] ?? 10;
    const gCoeffs: Record<string, any> = {};
    for (const [attr, weight] of Object.entries(Wg)) {
      if (Array.isArray(weight)) {
        gCoeffs[attr] = weight.map((seg: any) => {
          const from = seg.from ?? 1;
          const to = seg.to ?? 20;
          return { from, to, coeff: to - from > 0 ? (seg.pts ?? 0) / (scale * (to - from)) : 0 };
        });
      } else {
        gCoeffs[attr] = weight / (scale * (attrTestRanges[attr] ?? defaultRange));
      }
    }
    coeffs[g] = gCoeffs;
    const segments = profTest.by_group?.[g] ?? profTest.segments;
    if (segments?.length) {
      coeff_prof[g] = [...segments]
        .sort((a: any, b: any) => b.from - a.from)
        .map((seg: any) => {
          const from = seg.from ?? 1;
          const to = seg.to ?? 20;
          return { from, to, coeff: to - from > 0 ? (seg.pts ?? 0) / (scale * (to - from)) : 0 };
        });
    } else {
      coeff_prof[g] = profTest.points / (scale * profTest.range);
    }
    const clampContrib = (V: number, c: any): number =>
      Array.isArray(c)
        ? c.reduce(
            (s: number, { from, to, coeff }: any) =>
              s + (Math.max(from, Math.min(to, V)) - Math.max(from, Math.min(to, baseline))) * coeff,
            0,
          )
        : (V - baseline) * c;
    const sumForV = (V: number): number =>
      Object.values(gCoeffs).reduce((s: number, c: any) => s + clampContrib(V, c), 0);
    const gSynergies = Array.isArray(synergies[g]) ? synergies[g] : [];
    const synergyForV = (V: number): number =>
      gSynergies.reduce((sum: number, synergy: any) => sum + metaSynergyContribution(synergy, () => V), 0);
    thresholds[g] = [0, ...[11, 14, 17].map((v) => sumForV(v) + synergyForV(v))];

    const maxForCoeff = (c: any): number => {
      let max = -Infinity;
      for (let value = 1; value <= 20; value++) max = Math.max(max, clampContrib(value, c));
      return Number.isFinite(max) ? max : 0;
    };
    const cp = coeff_prof[g];
    const profAtNatural = (() => {
      if (!Array.isArray(cp)) return (20 - profBaseline) * (cp as number);
      let sum = cp.reduce(
        (total: number, { from, to, coeff }: any) =>
          total + (Math.max(from, Math.min(to, 20)) - Math.max(from, Math.min(to, profBaseline))) * coeff,
        0,
      );
      const bottom = cp[cp.length - 1];
      if (bottom && bottom.from > 1) {
        const extTo = bottom.from - 1;
        sum += (Math.max(1, Math.min(extTo, 20)) - Math.max(1, Math.min(extTo, profBaseline))) * bottom.coeff;
      }
      return sum;
    })();
    maxScores[g] =
      Object.values(gCoeffs).reduce((sum: number, c: any) => sum + maxForCoeff(c), 0) +
      gSynergies.reduce((sum: number, s: any) => sum + Math.max(0, s.points || 0), 0) +
      profAtNatural;
  }

  META_PRESET = {
    name: data.name || 'Custom',
    baseline,
    profBaseline,
    coeffs,
    coeff_prof,
    synergies,
    thresholds,
    maxScores,
    maxScore: Math.max(0, ...Object.values(maxScores)),
    playerFields: data.player_fields || {},
    ignoreZeroAttributes: data.ignore_zero_attributes === true,
  };
  metaRevision += 1;
  const seen = new Set<any>();
  for (const rows of [state.players || [], state.allPlayers || []]) {
    for (const p of rows) {
      if (seen.has(p)) continue;
      seen.add(p);
      delete p._meta;
      delete p._metaPosition;
      delete p._metaPa;
      delete p._metaByView;
      delete p._metaPaByView;
      delete p._metaGroupByView;
      delete p._metaPaGroupByView;
      delete p._metaGroup;
      delete p._metaPaGroup;
    }
  }
}

function pointsContribution(
  p: any,
  attrs: Record<string, number> | null,
  group: string,
): number | null {
  const preset = getPreset();
  const gCoeffs = preset.coeffs[group];
  if (!gCoeffs) return null;
  const baseline = preset.baseline ?? 8;
  const fields = preset.playerFields;
  const getAttrValue = (attr: string): number | null => {
    if (attr === 'Pressure') return p.pressure > 0 ? p.pressure : null;
    if (fields[attr] !== undefined) {
      const raw = p[fields[attr]];
      return raw != null && raw > 0 && raw <= 20 ? raw : null;
    }
    const value = attrs?.[attr];
    return value == null || (preset.ignoreZeroAttributes && value === 0) ? null : value;
  };
  let sum = 0;
  let hasAny = false;
  for (const [attr, coeff] of Object.entries(gCoeffs)) {
    const v = getAttrValue(attr);
    if (v == null) continue;
    if (Array.isArray(coeff)) {
      for (const { from, to, coeff: c } of coeff)
        sum += (Math.max(from, Math.min(to, v)) - Math.max(from, Math.min(to, baseline))) * c;
    } else {
      sum += (v - baseline) * coeff;
    }
    hasAny = true;
  }
  for (const synergy of preset.synergies?.[group] || []) {
    const bonus = metaSynergyContribution(synergy, getAttrValue);
    sum += bonus;
    if (bonus > 0) hasAny = true;
  }
  return hasAny ? sum : null;
}

/** Contribution of one attribute to the player's active meta group. */
export function metaAttributeContribution(
  p: any,
  attr: string,
  valueOverride?: number | null,
): number | null {
  const group = metaGroup(p);
  if (!group) return null;
  if (p?._domain) {
    if (!p._domain.detailsReady || !p._domain.attributeContributions) return null;
    const projectedValue = p._domain.projectedAttrs?.[attr];
    const useProjection =
      valueOverride != null &&
      Number.isFinite(Number(projectedValue)) &&
      Number(valueOverride) === Number(projectedValue);
    const contributions = useProjection
      ? p._domain.projectedAttributeContributions?.[group]
      : p._domain.attributeContributions?.[group];
    const contribution = contributions?.[attr];
    return Number.isFinite(contribution) ? contribution : null;
  }
  const coeff = getPreset().coeffs[group]?.[attr];
  if (coeff == null) return null;
  const baseline = getPreset().baseline ?? 8;
  const fields = getPreset().playerFields;
  const value =
    valueOverride != null
      ? Number(valueOverride)
      : attr === 'Pressure'
        ? Number(p?.pressure)
        : fields[attr] !== undefined
          ? Number(p?.[fields[attr]])
          : Number(p?.attrs?.[attr]);
  if (!Number.isFinite(value) || value <= 0) return null;
  if (Array.isArray(coeff)) {
    return coeff.reduce(
      (sum, segment) =>
        sum +
        (Math.max(segment.from, Math.min(segment.to, value)) -
          Math.max(segment.from, Math.min(segment.to, baseline))) *
          segment.coeff,
      0,
    );
  }
  return (value - baseline) * coeff;
}

function rawMetaByGroup(p: any, attrs: Record<string, number>, only?: Set<string>): Record<string, number> {
  const preset = getPreset();
  const out: Record<string, number> = {};
  // metaScoresByPosition only reads the groups of the player's own positions.
  // Scoring all preset groups (GK + 7 outfield) for every player is the main
  // cost of sorting a large dump by Meta, so restrict work to what is needed.
  const groups = only ? [...only].filter((g) => !!preset.coeffs[g]) : Object.keys(preset.coeffs);
  for (const g of groups) {
    const score = pointsContribution(p, attrs, g);
    if (score != null) out[g] = score;
  }
  return out;
}

export function positionGroup(pos: string): string {
  const groups = getPreset().coeffs;
  if (pos === 'AMC' && groups.AMC) return 'AMC';
  if ((pos === 'WBL' || pos === 'WBR') && groups.WB) return 'WB';
  return POS_TO_META_GROUP[pos];
}

export interface PositionScore {
  pos: string;
  group: string;
  label: string;
  prof: number | null;
  meta: number;
  effectiveMeta: number;
}

/** One row per trained position, sorted by best effective score. */
export function metaScoresByPosition(p: any, attrs: Record<string, number> | null): PositionScore[] {
  if (p?._domain) {
    if (!p._domain.detailsReady) return [];
    const rows = attrs === p._domain.projectedAttrs
      ? p._domain.metaPaPositionRows
      : attrs === p.attrs
        ? p._domain.metaPositionRows
        : null;
    return Array.isArray(rows) ? rows : [];
  }
  if (!attrs) return [];
  const preset = getPreset();
  const hasProf = hasPositionProficiency(p);
  const entries: [string, number | null][] = hasProf
    ? Object.entries(p.posProficiency || {})
    : (p.posArr || []).map((pos: string) => [pos, null]);
  // Only score the groups these positions map to (usually 1–2, not all 8).
  const groups = new Set<string>();
  for (const [pos] of entries) {
    const group = positionGroup(pos);
    if (group) groups.add(group);
  }
  const raw = rawMetaByGroup(p, attrs, groups);
  const seen = new Set<string>();
  return entries
    .map(([pos, prof]) => {
      if (seen.has(pos)) return null;
      seen.add(pos);
      const group = positionGroup(pos);
      const meta = raw[group];
      if (!group || meta == null) return null;
      let effectiveMeta: number;
      const cp = preset.coeff_prof[group] ?? 0;
      if (Array.isArray(cp) && prof != null) {
        const profBase = preset.profBaseline ?? 20;
        let term = 0;
        for (const { from, to, coeff } of cp)
          term += (Math.max(from, Math.min(to, prof)) - Math.max(from, Math.min(to, profBase))) * coeff;
        const bottom = cp[cp.length - 1];
        if (bottom && bottom.from > 1) {
          const extTo = bottom.from - 1;
          term += (Math.max(1, Math.min(extTo, prof)) - Math.max(1, Math.min(extTo, profBase))) * bottom.coeff;
        }
        effectiveMeta = meta + term;
      } else {
        effectiveMeta = meta + (prof != null ? (prof - preset.profBaseline) * (cp as number) * (prof < 15 ? 2 : 1) : 0);
      }
      return { pos, group, label: META_GROUP_LABEL[group], prof, meta, effectiveMeta };
    })
    .filter((x): x is PositionScore => x !== null)
    .sort((a, b) => b.effectiveMeta - a.effectiveMeta);
}

// Rows are already sorted by effective score, so retain the first on ties.
function preferredPosition(rows: PositionScore[]): PositionScore | undefined {
  return rows.reduce<PositionScore | undefined>((best, row) =>
    !best || (row.prof ?? 0) > (best.prof ?? 0) ? row : best, undefined);
}

/** Highest-proficiency (or explicitly requested) position meta score. */
export function metaScore(p: any, pos?: string | null): number | null {
  const view = normalizeMetaPosition(pos ?? state.metaViewPos);
  if (p?._domain) {
    if (!view) {
      p._metaGroup = p._domain.metaGroup ?? null;
      return p._domain.meta ?? null;
    }
    const score = p._domain.metaByPosition?.[view];
    p._metaGroup = p._domain.metaGroupByPosition?.[view] ?? null;
    return Number.isFinite(score) ? score : null;
  }
  if (!view) {
    if (p._meta !== undefined) return p._meta;
    if (!p.attrs) {
      p._metaGroup = null;
      p._meta = null;
      return null;
    }
    const rows = metaScoresByPosition(p, p.attrs);
    const chosen = preferredPosition(rows);
    p._metaPosition = chosen?.pos ?? null;
    p._metaGroup = chosen?.group ?? null;
    p._meta = chosen?.effectiveMeta ?? null;
    return p._meta;
  }
  // A specific view cannot use the best-score cache. Keep one small cache per
  // view instead so sorting/filtering a chosen position does not recompute every
  // player on every keystroke or every render.
  const cache = (p._metaByView ??= {});
  const groupCache = (p._metaGroupByView ??= {});
  if (cache[view] !== undefined) {
    p._metaGroup = groupCache[view] ?? null;
    return cache[view];
  }
  if (!p.attrs) {
    p._metaGroup = null;
    groupCache[view] = null;
    return (cache[view] = null);
  }
  const rows = metaScoresByPosition(p, p.attrs);
  const chosen = rows.find((r) => r.pos === view);
  p._metaGroup = chosen?.group ?? null;
  groupCache[view] = p._metaGroup;
  return (cache[view] = chosen?.effectiveMeta ?? null);
}

export function metaPosition(p: any): string | null {
  if (state.metaViewPos) return state.metaViewPos;
  if (p._domain) return p._domain.metaPosition || null;
  metaScore(p);
  return p._metaPosition ?? null;
}

export function metaGroup(p: any): string | null {
  if (p?._domain) {
    const view = normalizeMetaPosition(state.metaViewPos);
    return view
      ? p._domain.metaGroupByPosition?.[view] ?? null
      : p._domain.metaGroup ?? null;
  }
  if (p._metaGroup !== undefined) return p._metaGroup;
  metaScore(p);
  return p._metaGroup;
}

export function metaPaScore(p: any, pos?: string | null): number | null {
  const view = normalizeMetaPosition(pos ?? state.metaViewPos);
  if (p?._domain) {
    if (!view) {
      p._metaPaGroup = p._domain.metaPaGroup ?? null;
      return p._domain.metaPa ?? null;
    }
    const score = p._domain.metaPaByPosition?.[view];
    p._metaPaGroup = p._domain.metaGroupByPosition?.[view] ?? null;
    return Number.isFinite(score) ? score : null;
  }
  if (!view) {
    if (p._metaPa !== undefined) return p._metaPa;
    const cur = metaScore(p, view);
    if (cur == null) {
      p._metaPaGroup = null;
      p._metaPa = null;
      return null;
    }
    const proj = projectAttrs(p);
    if (!proj) {
      p._metaPaGroup = metaGroup(p);
      p._metaPa = cur;
      return cur;
    }
    const rows = metaScoresByPosition(p, proj);
    const best = preferredPosition(rows);
    p._metaPaGroup = best && best.effectiveMeta > cur ? best.group : metaGroup(p);
    p._metaPa = best ? Math.max(cur, best.effectiveMeta) : cur;
    return p._metaPa;
  }
  const cache = (p._metaPaByView ??= {});
  const groupCache = (p._metaPaGroupByView ??= {});
  if (cache[view] !== undefined) {
    p._metaPaGroup = groupCache[view] ?? null;
    return cache[view];
  }
  const cur = metaScore(p, view);
  if (cur == null) {
    p._metaPaGroup = null;
    groupCache[view] = null;
    return (cache[view] = null);
  }
  const currentGroup = metaGroup(p);
  const proj = projectAttrs(p);
  if (!proj) {
    p._metaPaGroup = currentGroup;
    groupCache[view] = currentGroup;
    return (cache[view] = cur);
  }
  const rows = metaScoresByPosition(p, proj);
  const chosen = rows.find((r) => r.pos === view);
  p._metaPaGroup = chosen && chosen.effectiveMeta > cur ? chosen.group : currentGroup;
  groupCache[view] = p._metaPaGroup;
  return (cache[view] = chosen ? Math.max(cur, chosen.effectiveMeta) : cur);
}

export function metaPaGroup(p: any): string | null {
  if (p?._domain) return p._domain.metaPaGroup ?? null;
  if (p._metaPaGroup !== undefined) return p._metaPaGroup;
  metaPaScore(p);
  return p._metaPaGroup;
}

export const fmtMeta = (v: number | null | undefined): string =>
  v == null || !Number.isFinite(v) ? '–' : (v >= 0 ? '+' : '') + v.toFixed(2);

export function metaClass(v: number | null, group: string | null): string {
  if (v == null) return '';
  const t = getPreset().thresholds[group || ''];
  if (!t) return 'g2';
  return v >= t[3] ? 'g5' : v >= t[2] ? 'g4' : v >= t[1] ? 'g3' : v >= t[0] ? 'g2' : 'g1';
}

/** English nation table keyed by the dump's stable numeric nation ID. */
export const NATIONS: Record<number, [string, number]> = {
  5: ['Algeria', 0], 6: ['Angola', 0], 7: ['Benin', 0], 8: ['Botswana', 0],
  9: ['Burkina Faso', 0], 10: ['Burundi', 0], 11: ['Cameroon', 0], 12: ['Cape Verde', 0],
  13: ['Central African Rep.', 0], 14: ['Chad', 0], 15: ['Djibouti', 0], 16: ['Egypt', 0],
  17: ['Equatorial Guinea', 0], 18: ['Ethiopia', 0], 19: ['Gabon', 0], 20: ['Gambia', 0],
  21: ['Ghana', 0], 22: ['Guinea', 0], 23: ['Guinea-Bissau', 0], 24: ['Ivory Coast', 0],
  25: ['Kenya', 0], 26: ['Lesotho', 0], 27: ['Liberia', 0], 28: ['Libya', 0],
  29: ['Madagascar', 0], 30: ['Malawi', 0], 31: ['Mali', 0], 32: ['Mauritania', 0],
  33: ['Mauritius', 0], 34: ['Morocco', 0], 35: ['Mozambique', 0], 36: ['Namibia', 0],
  37: ['Niger', 0], 38: ['Nigeria', 0], 39: ['Rwanda', 0], 40: ['São Tomé and Príncipe', 0],
  41: ['Senegal', 0], 42: ['Seychelles', 0], 43: ['Sierra Leone', 0], 44: ['Somalia', 0],
  45: ['South Africa', 0], 46: ['Sudan', 0], 47: ['Eswatini', 0], 48: ['Tanzania', 0],
  49: ['Congo', 0], 50: ['Togo', 0], 51: ['Tunisia', 0], 52: ['Uganda', 0],
  53: ['DR Congo', 0], 54: ['Zambia', 0], 55: ['Zimbabwe', 0], 129511: ['Eritrea', 0],
  919586: ['Comoros', 0], 13100103: ['Zanzibar', 0], 13113220: ['South Sudan', 0],
  917510: ['Réunion', 1], 918740: ['Mayotte', 1],
  106: ['Afghanistan', 0], 107: ['Bahrain', 0], 108: ['Bangladesh', 0], 109: ['Brunei', 0],
  110: ['China', 0], 111: ['Hong Kong (China PR)', 0], 112: ['India', 0], 113: ['Indonesia', 0],
  114: ['Iran', 0], 115: ['Iraq', 0], 116: ['Japan', 0], 117: ['Jordan', 0],
  118: ['Cambodia', 0], 119: ['Kazakhstan', 0], 120: ['Kuwait', 0], 121: ['Kyrgyzstan', 0],
  122: ['Laos', 0], 123: ['Lebanon', 0], 124: ['Macao (China PR)', 0], 125: ['Malaysia', 0],
  126: ['Maldives', 0], 127: ['Myanmar', 0], 128: ['Nepal', 0], 129: ['North Korea', 0],
  130: ['Oman', 0], 131: ['Pakistan', 0], 132: ['Qatar', 0], 133: ['Saudi Arabia', 0],
  134: ['Singapore', 0], 135: ['South Korea', 0], 136: ['Sri Lanka', 0], 137: ['Syria', 0],
  138: ['Chinese Taipei', 0], 139: ['Tajikistan', 0], 140: ['Thailand', 0], 141: ['Philippines', 0],
  142: ['Turkmenistan', 0], 143: ['UAE', 0], 144: ['Uzbekistan', 0], 145: ['Vietnam', 0],
  146: ['Yemen', 0], 1662: ['Palestine', 0], 131012: ['Bhutan', 0], 129505: ['Mongolia', 0],
  5626837: ['East Timor', 0],
  359: ['Antigua and Barbuda', 0], 360: ['Aruba', 1], 361: ['Barbados', 0], 362: ['Belize', 0],
  363: ['Bermuda', 0], 364: ['Canada', 0], 365: ['Cayman Islands', 0], 366: ['Costa Rica', 0],
  367: ['Cuba', 0], 368: ['Dominica', 0], 370: ['El Salvador', 0], 371: ['Grenada', 0],
  373: ['Guatemala', 0], 374: ['Guyana', 0], 375: ['Haiti', 0], 376: ['Honduras', 0],
  377: ['Jamaica', 0], 379: ['Mexico', 0], 380: ['Curaçao', 1], 381: ['Nicaragua', 0],
  382: ['Panama', 0], 383: ['Puerto Rico', 0], 384: ['St. Lucia', 0], 385: ['St. Kitts and Nevis', 0],
  386: ['St. Vincent', 0], 387: ['Suriname', 0], 388: ['Bahamas', 0], 389: ['Trinidad and Tobago', 0],
  390: ['United States', 0], 142527: ['Dominican Republic', 0], 129514: ['Anguilla', 0],
  129517: ['British Virgin Is.', 0], 129520: ['Montserrat', 0], 129523: ['US Virgin Islands', 0],
  129526: ['Turks and Caicos Is.', 0], 917496: ['French Guiana', 1], 917498: ['Guadeloupe', 1],
  917502: ['Martinique', 1], 917506: ['Sint Maarten', 1], 917508: ['Saint Martin', 1],
  82082526: ['St. Barthélemy', 1], 214395: ['Bonaire', 1],
  752: ['Albania', 0], 753: ['Andorra', 0], 754: ['Armenia', 0], 755: ['Austria', 1],
  756: ['Azerbaijan', 0], 757: ['Belgium', 1], 758: ['Belarus', 0], 759: ['Bosnia-Herzegovina', 0],
  760: ['Bulgaria', 1], 761: ['Croatia', 1], 762: ['Cyprus', 1], 763: ['Czechia', 1],
  764: ['Denmark', 1], 765: ['England', 0], 766: ['Estonia', 1], 767: ['Faroe Islands', 0],
  768: ['Finland', 1], 769: ['France', 1], 770: ['Georgia', 0], 771: ['Germany', 1],
  772: ['Greece', 1], 773: ['Hungary', 1], 774: ['Iceland', 1], 775: ['Israel', 0],
  776: ['Italy', 1], 777: ['Latvia', 1], 778: ['Liechtenstein', 1], 779: ['Lithuania', 1],
  780: ['Luxembourg', 1], 781: ['North Macedonia', 0], 782: ['Malta', 1], 783: ['Moldova', 0],
  784: ['Netherlands', 1], 785: ['Northern Ireland', 0], 786: ['Norway', 1], 787: ['Poland', 1],
  788: ['Portugal', 1], 789: ['Ireland', 1], 790: ['Romania', 1], 791: ['Russia', 0],
  792: ['San Marino', 0], 793: ['Scotland', 0], 794: ['Slovakia', 1], 795: ['Slovenia', 1],
  796: ['Spain', 1], 797: ['Sweden', 1], 798: ['Switzerland', 1], 799: ['Turkey', 0],
  800: ['Ukraine', 0], 801: ['Wales', 0], 802: ['Serbia', 0], 214394: ['Gibraltar', 0],
  217945: ['Kosovo', 0], 62002127: ['Montenegro', 0], 8162661: ['Monaco', 0],
  1435: ['Australia', 0], 1436: ['Cook Islands', 0], 1437: ['Fiji', 0], 1438: ['New Zealand', 0],
  1439: ['Papua New Guinea', 0], 1440: ['Solomon Islands', 0], 1441: ['Tahiti', 1],
  1442: ['Tonga', 0], 1443: ['Vanuatu', 0], 1444: ['Samoa', 0], 129504: ['American Samoa', 0],
  129508: ['Guam', 0], 129532: ['New Caledonia', 1], 918745: ['Wallis and Futuna', 1],
  918748: ['St. Pierre and Miquelon', 1], 209002: ['Kiribati', 0], 23008660: ['N. Mariana Islands', 0],
  23088616: ['Tuvalu', 0], 15064643: ['Micronesia', 0],
  1649: ['Argentina', 0], 1650: ['Bolivia', 0], 1651: ['Brazil', 0], 1652: ['Chile', 0],
  1653: ['Colombia', 0], 1654: ['Ecuador', 0], 1655: ['Paraguay', 0], 1656: ['Peru', 0],
  1657: ['Uruguay', 0], 1658: ['Venezuela', 0],
};
export const natLabel = (id: string | number): string => NATIONS[Number(id)]?.[0] ?? String(id);
const EU_NATION_NAMES = new Set(
  Object.values(NATIONS)
    .filter(([, eu]) => eu === 1)
    .map(([name]) => name.toLocaleLowerCase()),
);

/**
 * Current reader dumps keep the localized nation name in `nat` and add the
 * language-independent database ID as `natId`. Older dumps stored numeric IDs
 * directly in `nat`, so support both shapes.
 */
export const isEu = (p: any): boolean => {
  if (p?._domain) return !!p._domain.eu;
  const values = [
    p?.natId,
    ...(Array.isArray(p?.natIds) ? p.natIds : []),
    ...(Array.isArray(p?.nat) ? p.nat : []),
  ];
  return values.some((value: unknown) => {
    if (typeof value === 'number' || (typeof value === 'string' && value.trim() !== '')) {
      const id = Number(value);
      if (Number.isFinite(id) && NATIONS[id]?.[1] === 1) return true;
    }
    return typeof value === 'string' && EU_NATION_NAMES.has(value.trim().toLocaleLowerCase());
  });
};

// ---------- list/table labels ----------
/** Nationality list as one readable string (ids resolve through NATIONS). */
export function natsLabel(p: any): string {
  if (p?._domain) return p._domain.nationLabel || '–';
  const list: (string | number)[] = Array.isArray(p?.nat) ? p.nat : [];
  const names = list.map((n) => natLabel(n)).filter(Boolean);
  return names.length ? names.join(', ') : '–';
}

/** Positions as stored by the reader ("DC, DL" style). */
export const positionLabel = (p: any): string =>
  p?.pos || (Array.isArray(p?.posArr) ? p.posArr.join(', ') : '') || '–';

export const divisionLabel = (p: any): string => p?.div || '';

const FOOT_LABELS: Record<string, string> = {
  right: 'Right',
  rechts: 'Right',
  left: 'Left',
  links: 'Left',
  both: 'Both',
  beide: 'Both',
};
export const footLabel = (p: any): string => {
  const raw = String(p?.foot ?? '').trim();
  return raw ? FOOT_LABELS[raw.toLowerCase()] || raw : '–';
};

/** Club column: club name, national team, unknown club, or free agent. */
export function isOnLoan(p: any): boolean {
  const club = String(p?.club ?? '').trim().toLocaleLowerCase();
  const ownerClub = String(p?.ownerClub ?? '').trim().toLocaleLowerCase();
  return Boolean(club && ownerClub && club !== ownerClub);
}

export function clubLabel(p: any): string {
  if (p?._domain) return p._domain.clubLabel || 'Free agent';
  if (p?.club) return p.club;
  if (p?.ownerClub) return p.ownerClub;
  if (p?.clubRep > 0 && p.clubRep !== 0xffff) return 'Unknown club';
  return 'Free agent';
}

/** Transfer/availability flags shown in the Status column. */
export function statusFlags(p: any): string[] {
  if (Array.isArray(p?._domain?.statusFlags)) return p._domain.statusFlags;
  const out: string[] = [];
  if (isFree(p)) out.push('Free');
  if (p?.listed) out.push('Listed');
  if (p?.loanListed) out.push('Loan');
  if (p?.setForRelease) out.push('Release');
  if (p?.notForSale) out.push('NFS');
  return out;
}

/** Apply calculation results returned by the Go domain engine to loaded rows. */
export function applyDomainResults(results: Record<string, Record<string, any>>): void {
  if (!results || typeof results !== 'object') return;
  const players = rowsById(state.allPlayers);
  const staff = rowsById(state.staff);
  for (const [id, patch] of Object.entries(results)) {
    for (const row of [players.get(id), staff.get(id)]) {
      if (!row) continue;
      row._domain ||= {};
      Object.assign(row._domain, patch);
    }
  }
  const selectedPatch = results[String(state.selected?.id)];
  if (selectedPatch && state.selected) {
    state.selected = {
      ...state.selected,
      _domain: { ...state.selected._domain, ...selectedPatch },
    };
  }
}

// fmtMoney is re-exported so views can import one model module for cell values.
export { fmtMoney };


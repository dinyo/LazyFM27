// Squad analysis and club list calculations. Pure functions only.
// Ported from the compact legacy script 10-club-and-squad-analysis.js.

import { fmtMoneyFull } from './format';
import { getAge } from './models';
import {
  POS_ORDER,
  autoDetectBestFormation,
  indexPositionScores,
  matchesTeamFilter,
  scoreForPosition,
  slotFmPositions,
  type LineupResult,
  type Player,
  type Slot,
} from './bestxi';

export { fmtMeta, type Player, type Slot, type LineupResult } from './bestxi';

export interface Club {
  id?: number;
  name?: string;
  nation?: string;
  div?: string;
  league?: string;
  reputation?: number;
  rep?: number;
  [key: string]: unknown;
}

export interface ClubRange {
  min: string;
  max: string;
}

export interface ClubFilters {
  name: string;
  nation: string;
  division: string;
  ranges: Record<string, ClubRange>;
}

export interface Metric {
  key: string;
  label: string;
  get: (player: Player) => number | null;
}

export interface MetricColumn extends Metric {
  metric?: Metric;
}

const numeric = (value: unknown): number | null => {
  if (value == null || value === '') return null;
  const n = Number(value);
  return Number.isFinite(n) ? n : null;
};

export function positionSlots(formation: Slot[]): string[] {
  const seen = new Set<string>();
  return formation
    .flatMap(slotFmPositions)
    .filter((pos) => {
      if (seen.has(pos)) return false;
      seen.add(pos);
      return true;
    })
    .sort((a, b) => POS_ORDER.indexOf(a as never) - POS_ORDER.indexOf(b as never));
}

// Exact-position shortlist: a player is listed once per position at or above
// the proficiency threshold, using raw posArr when no proficiency data exists.
export function playersByExactPosition(
  players: Player[],
  positions: string[],
  threshold: number,
  groups: Set<string>,
): Map<string, Player[]> {
  const allowed = new Set(positions);
  const result = new Map(positions.map((pos) => [pos, [] as Player[]]));
  for (const player of players) {
    if (!matchesTeamFilter(player, groups)) continue;
    const proficiency = player.posProficiency;
    const hasProf = !!(proficiency && Object.keys(proficiency).length);
    const seen = new Set<string>();
    for (const pos of hasProf ? Object.keys(proficiency!) : player.posArr || []) {
      if (!allowed.has(pos) || seen.has(pos)) continue;
      if (hasProf && numeric(proficiency![pos])! < threshold) continue;
      seen.add(pos);
      result.get(pos)!.push(player);
    }
  }
  return result;
}

export function meetsProficiency(player: Player, pos: string, threshold: number): boolean {
  const proficiency = player.posProficiency;
  return proficiency && Object.keys(proficiency).length
    ? (numeric(proficiency[pos]) ?? 0) >= threshold
    : (player.posArr || []).includes(pos);
}

export function metricStats(players: Player[], getter: (p: Player) => number | null) {
  let min = Infinity;
  let max = -Infinity;
  let total = 0;
  let count = 0;
  for (const player of players) {
    const value = getter(player);
    if (value == null || !Number.isFinite(value)) continue;
    min = Math.min(min, value);
    max = Math.max(max, value);
    total += value;
    count++;
  }
  return count ? { min, average: total / count, max } : null;
}

export function metricText(key: string, value: number | null | undefined, decimals = true): string {
  if (value == null || !Number.isFinite(value)) return '–';
  if (key === 'meta' || key === 'metapa') return `${value >= 0 ? '+' : ''}${value.toFixed(2)}`;
  if (key === 'age') return decimals ? value.toFixed(1) : String(Math.round(value));
  return String(Math.round(value));
}

export function metricColumns(pos: string, hideCapa = false, hideMeta = false): Metric[] {
  const columns: Metric[] = [];
  if (!hideCapa) {
    columns.push(
      { key: 'ca', label: 'CA', get: (p) => (numeric(p.ca) && numeric(p.ca)! > 0 ? numeric(p.ca) : null) },
      { key: 'pa', label: 'PA', get: (p) => (numeric(p.pa) && numeric(p.pa)! > 0 ? numeric(p.pa) : null) },
    );
  }
  if (!hideMeta) {
    columns.push(
      { key: 'meta', label: 'Meta', get: (p) => scoreForPosition(p, pos, 'meta') },
      { key: 'metapa', label: 'PA Meta', get: (p) => scoreForPosition(p, pos, 'metapa') },
    );
  }
  columns.push({
    key: 'age',
    label: 'Age',
    get: (p) => {
      const age = getAge(p as never);
      return age != null && age > 0 ? age : null;
    },
  });
  return columns;
}

export function columnValue(player: Player, column: MetricColumn, pos: string): number | string | null {
  if (column.key === 'name') return player.name || '';
  if (column.metric) return column.metric.get(player);
  if (column.key === 'pos') return (player.posArr || []).join(', ');
  if (column.key === 'club') return player.club || '';
  return null;
}

// Stable sort: nulls always last, name/position sort ascending by default,
// numeric metrics descending. Ties keep the original order.
export function sortPlayers(
  players: Player[],
  columns: MetricColumn[],
  sortKey: string,
  direction: number,
  pos: string,
): Player[] {
  const dir = direction < 0 ? -1 : 1;
  return players
    .map((player, index) => ({ player, index, value: columnValue(player, columns.find((c) => c.key === sortKey) || columns[0], pos) }))
    .sort((a, b) => {
      if (a.value == null || a.value === '') return b.value == null || b.value === '' ? a.index - b.index : 1;
      if (b.value == null || b.value === '') return -1;
      const order =
        typeof a.value === 'number' && typeof b.value === 'number'
          ? a.value - b.value
          : String(a.value).localeCompare(String(b.value), 'en');
      return order * dir || a.index - b.index;
    })
    .map((entry) => entry.player);
}

export function topPlayers(
  players: Player[],
  columns: MetricColumn[],
  sortKey: string,
  direction: number,
  pos: string,
  limit: number,
): Player[] {
  return sortPlayers(players, columns, sortKey, direction, pos).slice(0, Math.max(0, Math.floor(limit)));
}

// ---------- club list ----------

export interface ClubColumn {
  key: string;
  label: string;
  get: (club: Club) => unknown;
  num?: boolean;
  money?: boolean;
  wage?: boolean;
}

const first = (club: Club, keys: string[]): unknown => {
  for (const key of keys) if (club[key] != null && club[key] !== '') return club[key];
  return null;
};

const FINANCE_KEYS = {
  balance: ['balance', 'clubBalance', 'club_balance'],
  transfer: ['transferBudget', 'transfer_budget'],
  allocatedTransfer: ['allocatedTransferBudget', 'allocated_transfer_budget'],
  remainingTransfer: [
    'remainingTransfer', 'transferRemaining', 'transferBudgetRemaining',
    'remainingTransferBudget', 'remaining_transfer',
  ],
  wage: ['wageBudget', 'wage_budget'],
  wageUsed: ['wageUsed', 'wage_used'],
  remainingWage: [
    'remainingWage', 'wageRemaining', 'wageBudgetRemaining',
    'remainingWageBudget', 'remaining_wage',
  ],
  training: ['trainingFacilities', 'trainingFacility', 'trainingFac', 'training_facilities'],
  youthTraining: [
    'youthTrainingFacilities', 'youthTrainingFacility', 'youthFacilities',
    'youth_training_facilities',
  ],
  juniorCoaching: ['juniorCoaching', 'junior_coaching'],
  youthRecruitment: [
    'youthRecruitment', 'youthRecruitmentNet', 'youthRecruitmentNetwork', 'youth_recruitment',
  ],
  corporateFacilities: [
    'corporateFacilities', 'corporateFacility', 'corporate_facilities',
  ],
};

const FINANCE_LIMITS: Array<{ keys: string[]; limit: number; absolute?: boolean }> = [
  { keys: FINANCE_KEYS.balance, limit: 100_000_000_000, absolute: true },
  { keys: FINANCE_KEYS.transfer, limit: 1_000_000_000 },
  { keys: FINANCE_KEYS.remainingTransfer, limit: 1_000_000_000 },
  { keys: FINANCE_KEYS.wage, limit: 100_000_000 },
  { keys: FINANCE_KEYS.wageUsed, limit: 100_000_000 },
  { keys: FINANCE_KEYS.remainingWage, limit: 100_000_000 },
];

function domainColumnValue(club: Club, key: string, fallback: () => unknown): number | null {
  const domain = (club as any)?._domain;
  const values = domain?.columnValues;
  if (domain?.financeReady && values && Object.hasOwn(values, key)) {
    return numeric(values[key]);
  }
  return numeric(fallback());
}

// Only show finance fields for clubs with a plausible senior squad and values.
export function clubFinanceIsValid(club: Club, seniorCount: number): boolean {
  if (!club || typeof club !== 'object' || seniorCount < 11) return false;
  for (const check of FINANCE_LIMITS) {
    const value = first(club, check.keys);
    if (value == null) continue;
    const amount = numeric(value);
    if (amount == null || (check.absolute ? Math.abs(amount) : amount) > check.limit) return false;
  }
  return true;
}

export function clubFinanceValue(club: Club, keys: string[], seniorCount: number): number | null {
  if (!clubFinanceIsValid(club, seniorCount)) return null;
  return numeric(first(club, keys));
}

const KNOWN_NATIONS = new Map([
  'argentina', 'australia', 'austria', 'belgium', 'brazil', 'canada', 'chile', 'china',
  'colombia', 'croatia', 'cyprus', 'czechia', 'denmark', 'england', 'finland', 'france',
  'germany', 'greece', 'hungary', 'iceland', 'india', 'indonesia', 'ireland', 'israel',
  'italy', 'japan', 'mexico', 'netherlands', 'northern ireland', 'norway', 'poland',
  'portugal', 'romania', 'saudi arabia', 'scotland', 'serbia', 'south africa', 'south korea',
  'spain', 'sweden', 'switzerland', 'turkey', 'ukraine', 'united arab emirates',
  'united states', 'uruguay', 'wales',
].map((nation) => [nation, nation.replace(/\b\w/g, (letter) => letter.toUpperCase())] as const));

/** Use explicit country qualifiers in competition names when the dump lacks club nation. */
export function clubNation(club: Club): string {
  const explicit = String(club.nation || '').trim();
  if (explicit) return explicit;
  const division = String(club.div || club.league || '');
  const parts = division.split(/[:;,|\/()–—-]+/).map((part) => part.trim().toLocaleLowerCase());
  for (const part of parts) {
    const nation = KNOWN_NATIONS.get(part);
    if (nation) return nation;
  }
  return '';
}

export function clubColumns(
  seniorCount?: (club: Club) => number,
  bestXiAverage?: (club: Club) => number | null,
  squadSize?: (club: Club) => number,
): ClubColumn[] {
  const finance = (key: string, keys: string[]) => (club: Club) => {
    const value = domainColumnValue(club, key, () => first(club, keys));
    if (value == null) return null;
    return seniorCount && !clubFinanceIsValid(club, seniorCount(club)) ? null : value;
  };
  const squad = squadSize
    ? [{ key: 'squad', label: 'Squad', num: true, get: (club: Club) => squadSize(club) } satisfies ClubColumn]
    : [];
  const bestXi = bestXiAverage
    ? [{ key: 'bestXi', label: 'Best XI', num: true, get: bestXiAverage } satisfies ClubColumn]
    : [];
  const financeColumns: ClubColumn[] = [
    { key: 'balance', label: 'Balance', money: true, get: finance('balance', FINANCE_KEYS.balance) },
    { key: 'transferBudget', label: 'Transfer budget', money: true, get: finance('transferBudget', FINANCE_KEYS.transfer) },
    { key: 'allocatedTransferBudget', label: 'Transfer allocated', money: true, get: finance('allocatedTransferBudget', FINANCE_KEYS.allocatedTransfer) },
    { key: 'remainingTransfer', label: 'Transfer remaining', money: true, get: finance('remainingTransfer', FINANCE_KEYS.remainingTransfer) },
    { key: 'wageBudget', label: 'Wage budget', money: true, wage: true, get: finance('wageBudget', FINANCE_KEYS.wage) },
    {
      key: 'wageUsed', label: 'Wage used', money: true, wage: true,
      get: (club) => domainColumnValue(club, 'wageUsed', () => {
        const used = numeric(first(club, FINANCE_KEYS.wageUsed));
        if (used != null) return used;
        const budget = numeric(first(club, FINANCE_KEYS.wage));
        const remaining = numeric(first(club, FINANCE_KEYS.remainingWage));
        return budget != null && remaining != null ? budget - remaining : null;
      }),
    },
    { key: 'trainingFacilities', label: 'Training facilities', num: true, get: (c) => domainColumnValue(c, 'trainingFacilities', () => first(c, FINANCE_KEYS.training)) },
    { key: 'youthTrainingFacilities', label: 'Youth facilities', num: true, get: (c) => domainColumnValue(c, 'youthTrainingFacilities', () => first(c, FINANCE_KEYS.youthTraining)) },
    { key: 'juniorCoaching', label: 'Junior coaching', num: true, get: (c) => domainColumnValue(c, 'juniorCoaching', () => first(c, FINANCE_KEYS.juniorCoaching)) },
    { key: 'youthRecruitment', label: 'Youth recruitment', num: true, get: (c) => domainColumnValue(c, 'youthRecruitment', () => first(c, FINANCE_KEYS.youthRecruitment)) },
    { key: 'corporateFacilities', label: 'Corporate facilities', num: true, get: (c) => domainColumnValue(c, 'corporateFacilities', () => first(c, FINANCE_KEYS.corporateFacilities)) },
  ];
  return [
    { key: 'name', label: 'Club', get: (c) => c.name || '' },
    { key: 'nation', label: 'Nation', get: clubNation },
    { key: 'division', label: 'Division', get: (c) => c.div || c.league || '' },
    ...squad,
    {
      key: 'reputation', label: 'Reputation', num: true,
      get: (c) => domainColumnValue(c, 'reputation', () => c.reputation ?? c.rep),
    },
    ...bestXi,
    ...financeColumns,
  ];
}

export function clubKey(club: Club): string {
  const id = Number(club.id) || 0;
  return id > 0 ? `id:${id}` : `name:${String(club.name || '').toLowerCase()}`;
}

const collator = new Intl.Collator('en', { numeric: true, sensitivity: 'base' });
const clubTextCache = new WeakMap<object, { name: string; nation: string; division: string }>();

function clubText(club: Club): { name: string; nation: string; division: string } {
  const cached = clubTextCache.get(club);
  if (cached) return cached;
  const value = {
    name: String(club.name || '').toLowerCase(),
    nation: clubNation(club).toLowerCase(),
    division: String(club.div || club.league || '').toLowerCase(),
  };
  clubTextCache.set(club, value);
  return value;
}

export function sortClubs(
  clubs: Club[],
  key: string,
  direction: number,
  columns: ClubColumn[],
): Club[] {
  const column = columns.find((c) => c.key === key) || columns[0];
  const values = clubs.map((club) => column.get(club));
  const order = clubs.map((_, index) => index);
  order.sort((a, b) => {
    const av = values[a];
    const bv = values[b];
    if (av == null || av === '') return bv == null || bv === '' ? a - b : 1;
    if (bv == null || bv === '') return -1;
    const compare =
      typeof av === 'number' && typeof bv === 'number'
        ? av - bv
        : collator.compare(String(av), String(bv));
    return compare * (direction < 0 ? -1 : 1) || a - b;
  });
  return order.map((index) => clubs[index]);
}

export function filterClubs(
  clubs: Club[],
  filters: { name?: string; nation?: string; division?: string },
): Club[] {
  const name = (filters.name || '').trim().toLowerCase();
  const nation = (filters.nation || '').trim().toLowerCase();
  const division = (filters.division || '').trim().toLowerCase();
  return clubs.filter((club) => {
    const text = clubText(club);
    if (name && !text.name.includes(name)) return false;
    if (nation && !text.nation.includes(nation)) return false;
    if (division && !text.division.includes(division)) return false;
    return true;
  });
}

export function clubMoneyText(value: unknown): string {
  const amount = numeric(value);
  return amount == null ? '–' : fmtMoneyFull(amount);
}

export interface ClubPlayerIndex {
  byId: Map<number, Player[]>;
  byName: Map<string, Player[]>;
}

export function indexPlayersByClub(players: Player[], groups?: Set<string>): ClubPlayerIndex {
  const byId = new Map<number, Player[]>();
  const byName = new Map<string, Player[]>();
  const add = (map: Map<number, Player[]> | Map<string, Player[]>, key: number | string, player: Player) => {
    const list = map.get(key as never) || [];
    list.push(player);
    map.set(key as never, list as never);
  };
  for (const player of players) {
    if (groups && !matchesTeamFilter(player, groups)) continue;
    const id = Number(player.clubId) || 0;
    if (id > 0) add(byId, id, player);
    const name = String(player.club || '').trim().toLowerCase();
    if (name) add(byName, name, player);
  }
  return { byId, byName };
}

export interface ClubBestXi {
  formation: string;
  lineup: LineupResult['lineup'];
  average: number | null;
  filled: number;
}

export function squadForClub(club: Club, index: ClubPlayerIndex): Player[] {
  const id = Number(club.id) || 0;
  const byId = id > 0 ? index.byId.get(id) : undefined;
  return byId || index.byName.get(String(club.name || '').trim().toLowerCase()) || [];
}

export function calculateClubBestXi(club: Club, index: ClubPlayerIndex, threshold = 15): ClubBestXi | null {
  const squad = squadForClub(club, index);
  const best = autoDetectBestFormation(squad, 'meta', threshold, indexPositionScores(squad));
  if (!best.key || !best.result) return null;
  return {
    formation: best.key,
    lineup: best.result.lineup,
    average: best.result.average,
    filled: best.result.filled,
  };
}

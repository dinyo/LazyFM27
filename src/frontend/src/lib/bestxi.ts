// Best XI calculations. Pure functions only: no Vue, no store access, no DOM.
// Ported from the compact legacy scripts 09-best-xi.js, keeping one small
// function per calculation instead of a generic engine.

import { POS_TO_META_GROUP, positionGroup, fmtMeta, hasPositionProficiency, metaScore, metaPaScore, teamGroup } from './models';
import { playingTimeScore } from './playing-time';

export { POS_TO_META_GROUP, fmtMeta, hasPositionProficiency };

export interface Player {
  id: number | string;
  name?: string;
  attrs?: Record<string, number>;
  posArr?: string[];
  posProficiency?: Record<string, number>;
  club?: string;
  clubId?: number;
  teamType?: string | number;
  isYouth?: boolean;
  ca?: number;
  pa?: number;
  [key: string]: unknown;
}

export interface Slot {
  role: string;
  line: string;
  side: string;
  t: number;
  l: number;
}

export function isValidFormation(value: unknown): value is Slot[] {
  return Array.isArray(value) && value.length === 11 && value.every((item) => {
    if (!item || typeof item !== 'object') return false;
    const slot = item as Partial<Slot>;
    return typeof slot.role === 'string' &&
      typeof slot.line === 'string' &&
      typeof slot.side === 'string' &&
      Number.isFinite(Number(slot.t)) && Number(slot.t) >= 0 && Number(slot.t) <= 100 &&
      Number.isFinite(Number(slot.l)) && Number(slot.l) >= 0 && Number(slot.l) <= 100;
  });
}

export interface ScoredSlot {
  player: Player | null;
  score: number;
  group: string | null;
  pos: string;
  role: string;
  t: number;
  l: number;
}

export interface LineupResult {
  lineup: ScoredSlot[];
  score: number;
  average: number | null;
  filled: number;
}

export const TEAM_GROUPS = ['first', 'res', 'youth'] as const;
export const POS_ORDER = [
  'GK', 'DC', 'DL', 'DR', 'WBL', 'WBR', 'DM', 'MC', 'ML', 'MR', 'AML', 'AMR', 'AMC', 'ST',
] as const;

export function posMetaGroup(pos: string): string | null {
  return positionGroup(pos) ?? null;
}

const slot = (role: string, line: string, side: string, t: number, l: number): Slot => ({ role, line, side, t, l });
const goalkeeper = () => [slot('gk', 'gk', 'C', 90, 50)];
const backFour = () => [
  slot('fb', 'df', 'L', 75, 15), slot('cd', 'df', 'CL', 75, 35),
  slot('cd', 'df', 'CR', 75, 65), slot('fb', 'df', 'R', 75, 85),
];
const backFive = () => [
  slot('wb', 'df', 'L', 65, 12), slot('cd', 'df', 'CL', 75, 30),
  slot('cd', 'df', 'C', 75, 50), slot('cd', 'df', 'CR', 75, 70),
  slot('wb', 'df', 'R', 65, 88),
];

// All 14 selectable formations (coordinates are percentages on the pitch).
export const XI_FORMATIONS: Record<string, Slot[]> = {
  '4-2-4 DM Wide': [
    slot('af', 'fw', 'CL', 15, 35), slot('af', 'fw', 'CR', 15, 65),
    slot('wing', 'am', 'L', 30, 15), slot('wing', 'am', 'R', 30, 85),
    slot('dm', 'dm', 'CL', 55, 35), slot('dm', 'dm', 'CR', 55, 65),
    ...backFour(), ...goalkeeper(),
  ],
  '4-2-3-1 DM AM Wide': [
    slot('af', 'fw', 'C', 15, 50), slot('wing', 'am', 'L', 30, 15),
    slot('am', 'am', 'C', 30, 50), slot('wing', 'am', 'R', 30, 85),
    slot('dm', 'dm', 'CL', 55, 35), slot('dm', 'dm', 'CR', 55, 65),
    ...backFour(), ...goalkeeper(),
  ],
  '4-3-3 DM Wide': [
    slot('af', 'fw', 'C', 15, 50), slot('wing', 'am', 'L', 25, 15),
    slot('wing', 'am', 'R', 25, 85), slot('cm', 'cm', 'CL', 45, 30),
    slot('cm', 'cm', 'CR', 45, 70), slot('dm', 'dm', 'C', 60, 50),
    ...backFour(), ...goalkeeper(),
  ],
  '4-4-2': [
    slot('af', 'fw', 'CL', 15, 35), slot('af', 'fw', 'CR', 15, 65),
    slot('wing', 'cm', 'L', 45, 15), slot('cm', 'cm', 'CL', 45, 35),
    slot('cm', 'cm', 'CR', 45, 65), slot('wing', 'cm', 'R', 45, 85),
    ...backFour(), ...goalkeeper(),
  ],
  '5-3-2 DM WB': [
    slot('af', 'fw', 'CL', 15, 35), slot('af', 'fw', 'CR', 15, 65),
    slot('cm', 'cm', 'CL', 45, 35), slot('cm', 'cm', 'CR', 45, 65),
    slot('dm', 'dm', 'C', 57, 50), ...backFive(), ...goalkeeper(),
  ],
  '5-2-3 DM Wide': [
    slot('af', 'fw', 'C', 15, 50), slot('wing', 'am', 'L', 25, 15),
    slot('wing', 'am', 'R', 25, 85), slot('dm', 'dm', 'CL', 55, 35),
    slot('dm', 'dm', 'CR', 55, 65), ...backFive(), ...goalkeeper(),
  ],
  '4-4-2 Diamond Narrow': [
    slot('af', 'fw', 'CL', 15, 35), slot('af', 'fw', 'CR', 15, 65),
    slot('am', 'am', 'C', 30, 50), slot('cm', 'cm', 'CL', 45, 35),
    slot('cm', 'cm', 'CR', 45, 65), slot('dm', 'dm', 'C', 58, 50),
    ...backFour(), ...goalkeeper(),
  ],
  '5-2-2-1 DM AM': [
    slot('af', 'fw', 'C', 15, 50), slot('am', 'am', 'CL', 30, 38),
    slot('am', 'am', 'CR', 30, 62), slot('dm', 'dm', 'CL', 55, 35),
    slot('dm', 'dm', 'CR', 55, 65), ...backFive(), ...goalkeeper(),
  ],
  '5-2-1-2 DM AM': [
    slot('af', 'fw', 'CL', 15, 35), slot('af', 'fw', 'CR', 15, 65),
    slot('am', 'am', 'C', 30, 50), slot('dm', 'dm', 'CL', 55, 35),
    slot('dm', 'dm', 'CR', 55, 65), ...backFive(), ...goalkeeper(),
  ],
  '5-3-2': [
    slot('af', 'fw', 'CL', 15, 35), slot('af', 'fw', 'CR', 15, 65),
    slot('cm', 'cm', 'CL', 45, 30), slot('cm', 'cm', 'C', 45, 50),
    slot('cm', 'cm', 'CR', 45, 70), ...backFive(), ...goalkeeper(),
  ],
  '4-2-4': [
    slot('af', 'fw', 'CL', 15, 35), slot('af', 'fw', 'CR', 15, 65),
    slot('wing', 'am', 'L', 30, 15), slot('wing', 'am', 'R', 30, 85),
    slot('cm', 'cm', 'CL', 50, 35), slot('cm', 'cm', 'CR', 50, 65),
    ...backFour(), ...goalkeeper(),
  ],
  '5-4-1': [
    slot('af', 'fw', 'C', 15, 50), slot('wing', 'cm', 'L', 45, 15),
    slot('cm', 'cm', 'CL', 45, 35), slot('cm', 'cm', 'CR', 45, 65),
    slot('wing', 'cm', 'R', 45, 85), ...backFive(), ...goalkeeper(),
  ],
  '4-1-4-1': [
    slot('af', 'fw', 'C', 15, 50), slot('wing', 'cm', 'L', 40, 15),
    slot('cm', 'cm', 'CL', 40, 35), slot('cm', 'cm', 'CR', 40, 65),
    slot('wing', 'cm', 'R', 40, 85), slot('dm', 'dm', 'C', 55, 50),
    ...backFour(), ...goalkeeper(),
  ],
  '3-4-3': [
    slot('af', 'fw', 'C', 15, 50), slot('wing', 'am', 'L', 25, 20),
    slot('wing', 'am', 'R', 25, 80), slot('cm', 'cm', 'CL', 45, 35),
    slot('cm', 'cm', 'CR', 45, 65), slot('wb', 'dm', 'L', 55, 15),
    slot('wb', 'dm', 'R', 55, 85), slot('cd', 'df', 'CL', 75, 30),
    slot('cd', 'df', 'C', 75, 50), slot('cd', 'df', 'CR', 75, 70),
    ...goalkeeper(),
  ],
};

export const XI_SELECTABLE_KEYS = Object.keys(XI_FORMATIONS);

export const XI_FORMATION_ALIASES: Record<string, string> = {
  '4-3-3': '4-3-3 DM Wide',
  '4-2-3-1': '4-2-3-1 DM AM Wide',
};

// The meta group a slot uses for weights and score colouring.
export function slotMetaGroup(s: Slot): string | null {
  switch (s.role) {
    case 'gk': case 'sk': return 'GK';
    case 'cd': case 'bpd': return 'DC';
    case 'fb': case 'wb': return 'FB';
    case 'dm': case 'dlp': case 'bwm': return 'DM';
    case 'cm': case 'b2b': case 'ap': return 'MC';
    case 'wing': case 'if': return s.line === 'cm' ? 'WM' : 'AM';
    case 'am': return 'AM';
    case 'af': case 'poacher': case 'tm': case 'cf': return 'ST';
    default: return null;
  }
}

// Exact FM position codes a slot accepts, so AML and AMC never share a score.
export function slotFmPositions(s: Slot): string[] {
  const side = s.side;
  switch (s.role) {
    case 'gk': case 'sk': return ['GK'];
    case 'cd': case 'bpd': return ['DC'];
    case 'fb':
      if (side === 'L' || side === 'CL') return ['DL'];
      if (side === 'R' || side === 'CR') return ['DR'];
      return ['DL', 'DR'];
    case 'wb':
      if (side === 'L' || side === 'CL') return ['WBL'];
      if (side === 'R' || side === 'CR') return ['WBR'];
      return ['WBL', 'WBR'];
    case 'dm': case 'dlp': case 'bwm': return ['DM'];
    case 'cm': case 'b2b': case 'ap': return ['MC'];
    case 'wing': case 'if':
      if (s.line === 'am') {
        if (side === 'L' || side === 'CL') return ['AML'];
        if (side === 'R' || side === 'CR') return ['AMR'];
        return ['AML', 'AMR'];
      }
      if (side === 'L' || side === 'CL') return ['ML'];
      if (side === 'R' || side === 'CR') return ['MR'];
      return ['ML', 'MR'];
    case 'am': return ['AMC'];
    case 'af': case 'poacher': case 'tm': case 'cf': return ['ST'];
    default: return [];
  }
}

export function canPlaySlot(p: Player, s: Slot): boolean {
  const pos = hasPositionProficiency(p)
    ? Object.keys(p.posProficiency as Record<string, number>)
    : p.posArr || [];
  if (!pos.length) return false;
  const side = s.side;
  switch (s.role) {
    case 'gk': case 'sk': return pos.includes('GK');
    case 'cd': case 'bpd': return pos.includes('DC');
    case 'fb': case 'wb':
      if (side === 'L' || side === 'CL') return pos.includes('DL') || pos.includes('WBL');
      if (side === 'R' || side === 'CR') return pos.includes('DR') || pos.includes('WBR');
      return ['DL', 'DR', 'WBL', 'WBR'].some((x) => pos.includes(x));
    case 'dm': case 'dlp': case 'bwm': return pos.includes('DM');
    case 'cm': case 'b2b': case 'ap': return pos.includes('MC');
    case 'wing': case 'if':
      if (side === 'L' || side === 'CL') return pos.includes('AML') || pos.includes('ML');
      if (side === 'R' || side === 'CR') return pos.includes('AMR') || pos.includes('MR');
      return ['AML', 'AMR', 'ML', 'MR'].some((x) => pos.includes(x));
    case 'am': return pos.includes('AMC');
    case 'af': case 'poacher': case 'tm': case 'cf': return pos.includes('ST');
    default: return false;
  }
}

export function numeric(value: unknown): number | null {
  if (typeof value === 'number') return Number.isFinite(value) ? value : null;
  if (value && typeof value === 'object' && 'effectiveMeta' in value) {
    return numeric((value as { effectiveMeta: unknown }).effectiveMeta);
  }
  return null;
}

// Effective meta for one exact FM position. PA mode takes the better of current
// and projected attributes, without changing the proficiency term.
export function scoreForPosition(p: Player, pos: string, mode: 'meta' | 'metapa' = 'meta'): number | null {
  if (!p.attrs || !pos) return null;
  const current = numeric(metaScore(p as never, pos));
  if (mode !== 'metapa') return current;
  const projected = numeric(metaPaScore(p as never, pos));
  if (projected == null) return current;
  return current == null ? projected : Math.max(current, projected);
}

export type ScoreIndex = Map<Player, Map<string, number>>;

export function indexPositionScores(squad: Player[], mode: 'meta' | 'metapa' = 'meta'): ScoreIndex {
  const index: ScoreIndex = new Map();
  for (const p of squad) {
    const positions = hasPositionProficiency(p)
      ? Object.keys(p.posProficiency as Record<string, number>)
      : p.posArr || [];
    const byPosition = new Map<string, number>();
    for (const pos of positions) {
      const score = scoreForPosition(p, pos, mode);
      if (score != null) byPosition.set(pos, score);
    }
    index.set(p, byPosition);
  }
  return index;
}

interface Candidate {
  player: Player;
  score: number;
  group: string | null;
  pos: string;
}

// Best allowed exact position for a player at one slot, honouring the proficiency floor.
export function bestForSlot(
  p: Player,
  s: Slot,
  scores: Map<string, number> | undefined,
  allowed: string[] = slotFmPositions(s),
  threshold = 15,
): Candidate | null {
  if ((!p.attrs && !scores?.size) || !canPlaySlot(p, s)) return null;
  const hasProf = hasPositionProficiency(p);
  let best: Candidate | null = null;
  for (const pos of allowed) {
    const prof = p.posProficiency?.[pos];
    if (hasProf ? prof == null || prof < threshold : !(p.posArr || []).includes(pos)) continue;
    const score = scores ? scores.get(pos) : scoreForPosition(p, pos);
    if (score == null || !Number.isFinite(score)) continue;
    if (!best || score > best.score) best = { player: p, score, group: posMetaGroup(pos), pos };
  }
  return best;
}

// Hungarian algorithm for a rectangular cost matrix (rows <= columns).
// Returns the chosen column for each row, or -1 for an unassigned row.
export function solveMinCostAssignment(costs: number[][]): number[] {
  const rows = costs.length;
  if (!rows) return [];
  const columns = costs[0].length;
  if (columns < rows) throw new Error('Assignment matrix needs at least as many columns as rows.');

  const rowPotential = new Array<number>(rows + 1).fill(0);
  const colPotential = new Array<number>(columns + 1).fill(0);
  const matchedRow = new Array<number>(columns + 1).fill(0);
  const previousColumn = new Array<number>(columns + 1).fill(0);

  for (let row = 1; row <= rows; row++) {
    matchedRow[0] = row;
    let currentColumn = 0;
    const minCost = new Array<number>(columns + 1).fill(Infinity);
    const used = new Array<boolean>(columns + 1).fill(false);
    do {
      used[currentColumn] = true;
      const currentRow = matchedRow[currentColumn];
      let delta = Infinity;
      let nextColumn = 0;
      for (let col = 1; col <= columns; col++) {
        if (used[col]) continue;
        const reduced = costs[currentRow - 1][col - 1] - rowPotential[currentRow] - colPotential[col];
        if (reduced < minCost[col]) {
          minCost[col] = reduced;
          previousColumn[col] = currentColumn;
        }
        if (minCost[col] < delta) {
          delta = minCost[col];
          nextColumn = col;
        }
      }
      for (let col = 0; col <= columns; col++) {
        if (used[col]) {
          rowPotential[matchedRow[col]] += delta;
          colPotential[col] -= delta;
        } else {
          minCost[col] -= delta;
        }
      }
      currentColumn = nextColumn;
    } while (matchedRow[currentColumn] !== 0);
    do {
      const next = previousColumn[currentColumn];
      matchedRow[currentColumn] = matchedRow[next];
      currentColumn = next;
    } while (currentColumn !== 0);
  }

  const assignment = new Array<number>(rows).fill(-1);
  for (let col = 1; col <= columns; col++) {
    if (matchedRow[col] > 0) assignment[matchedRow[col] - 1] = col - 1;
  }
  return assignment;
}

export function averageScore(result: LineupResult | null): number | null {
  const scores = (result?.lineup || [])
    .filter((s) => s.player && Number.isFinite(s.score))
    .map((s) => s.score);
  return scores.length ? scores.reduce((sum, x) => sum + x, 0) / scores.length : null;
}

// Coverage beats meta: a filled slot is always worth more than a higher score
// in a slot that would otherwise be empty. Dummy columns represent vacancies.
export function playingTimeXI(squad: Player[], formation: Slot[], meta: ScoreIndex, threshold: number): LineupResult {
  const priorities: ScoreIndex = new Map();
  let maxScore = 1;
  for (const scores of meta.values()) {
    for (const score of scores.values()) maxScore = Math.max(maxScore, Math.abs(score));
  }
  const scale = (2 * formation.length + 1) * maxScore;
  for (const player of squad) {
    const happiness = playingTimeScore(player.playingTimeHappiness);
    const scores = meta.get(player);
    if (happiness == null || !scores?.size) continue;
    // A one-point difference outweighs the entire XI's Meta tie-break.
    priorities.set(player, new Map([...scores].map(([pos, score]) =>
      [pos, -happiness + score / scale])));
  }
  const result = findOptimalLineup([...priorities.keys()], formation, priorities, threshold);
  for (const slot of result.lineup) {
    if (slot.player) slot.score = playingTimeScore(slot.player.playingTimeHappiness)!;
  }
  result.score = result.lineup.reduce((sum, slot) => sum + slot.score, 0);
  result.average = result.filled ? result.score / result.filled : null;
  return result;
}

export function findOptimalLineup(
  squad: Player[],
  formation: Slot[],
  positionScores?: ScoreIndex,
  threshold = 15,
): LineupResult {
  const scores = positionScores ?? indexPositionScores(squad);
  const slotGroups = formation.map(slotMetaGroup);
  const allowed = formation.map(slotFmPositions);

  const candidates = formation.map((s, i) =>
    squad
      .map((p) => {
        const best = bestForSlot(p, s, scores.get(p), allowed[i], threshold);
        return best ? { player: best.player, score: best.score, group: best.group, pos: best.pos } : null;
      })
      .filter((x): x is Candidate => x !== null)
      .sort((a, b) => b.score - a.score)
      .slice(0, 11),
  );

  // Eleven candidates per slot suffice: at most ten other slots can take a
  // higher-ranked player, so a lower-ranked candidate can never be required.
  const pool: Player[] = [];
  const seen = new Set<unknown>();
  for (const list of candidates) {
    for (const c of list) {
      if (!seen.has(c.player.id)) {
        seen.add(c.player.id);
        pool.push(c.player);
      }
    }
  }
  const allScores = candidates.flat().map((c) => c.score);
  const minScore = allScores.length ? Math.min(...allScores) : 0;
  const maxAbs = allScores.length ? Math.max(Math.abs(Math.min(...allScores)), Math.abs(Math.max(...allScores))) : 0;
  const bonus = (2 * maxAbs + 1) * (formation.length + 1);
  const forbidden = bonus + Math.abs(minScore) + 1;
  const maps = candidates.map((list) => new Map(list.map((c) => [c.player.id, c])));

  const costs = maps.map((map) => [
    ...pool.map((p) => {
      const c = map.get(p.id);
      return c ? -(bonus + c.score) : forbidden;
    }),
    ...new Array<number>(formation.length).fill(0),
  ]);
  const assigned = solveMinCostAssignment(costs);

  const lineup: ScoredSlot[] = formation.map((s, i) => {
    const col = assigned[i];
    const c = col >= 0 && col < pool.length ? maps[i].get(pool[col].id) : undefined;
    return c
      ? { player: c.player, score: c.score, group: c.group, pos: c.pos, role: s.role, t: s.t, l: s.l }
      : { player: null, score: 0, group: slotGroups[i], pos: allowed[i][0] || '', role: s.role, t: s.t, l: s.l };
  });
  const result: LineupResult = { lineup, score: 0, average: null, filled: 0 };
  result.score = lineup.reduce((sum, s) => sum + s.score, 0);
  result.filled = lineup.filter((s) => s.player).length;
  result.average = averageScore(result);
  return result;
}

// Coverage-first auto formation. The score index can be supplied by callers
// (and tests) that already computed it for another purpose.
export function autoDetectBestFormation(
  squad: Player[],
  mode: 'meta' | 'metapa' = 'meta',
  threshold = 15,
  positionScores?: ScoreIndex,
): { key: string | null; result: LineupResult | null } {
  const index = positionScores ?? indexPositionScores(squad, mode);
  let key: string | null = null;
  let result: LineupResult | null = null;
  let bestFilled = -1;
  let bestAverage = -Infinity;
  for (const candidateKey of XI_SELECTABLE_KEYS) {
    const candidate = findOptimalLineup(squad, XI_FORMATIONS[candidateKey], index, threshold);
    const average = candidate.average ?? -Infinity;
    if (candidate.filled > bestFilled || (candidate.filled === bestFilled && average > bestAverage)) {
      bestFilled = candidate.filled;
      bestAverage = average;
      key = candidateKey;
      result = candidate;
    }
  }
  return { key, result };
}

export function selectedTeamGroups(filter: unknown): Set<string> {
  const source = Array.isArray(filter) ? filter : ['first'];
  return new Set(source.filter((g): g is string => TEAM_GROUPS.includes(g as never)));
}

export function matchesTeamFilter(player: Player, groups: Set<string>): boolean {
  return groups.has(String(teamGroup(player)));
}

export interface RemainingRow {
  player: Player;
  pos: string;
  group: string | null;
  proficiency: number | null;
  score: number | null;
}
export interface RemainingGroup {
  pos: string;
  rows: RemainingRow[];
}

// Players not used in the XI, grouped by the positions they can still play.
export function remainingByPosition(
  players: Player[],
  scores: ScoreIndex,
  threshold = 15,
): RemainingGroup[] {
  const groups = new Map<string, RemainingRow[]>(POS_ORDER.map((pos) => [pos, []]));
  for (const player of players) {
    const hasProf = hasPositionProficiency(player);
    for (const pos of POS_ORDER) {
      const prof = player.posProficiency?.[pos];
      if (hasProf ? prof == null || prof < threshold : !(player.posArr || []).includes(pos)) continue;
      groups.get(pos)!.push({
        player,
        pos,
        group: posMetaGroup(pos),
        proficiency: hasProf ? Number(prof) : null,
        score: scores.get(player)?.get(pos) ?? null,
      });
    }
  }
  return [...groups]
    .filter(([, rows]) => rows.length)
    .map(([pos, rows]) => ({
      pos,
      rows: rows.sort(
        (a, b) =>
          (b.score ?? -Infinity) - (a.score ?? -Infinity) ||
          String(a.player.name || '').localeCompare(String(b.player.name || ''), 'en'),
      ),
    }));
}

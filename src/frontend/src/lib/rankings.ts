import { ref, type Ref } from 'vue';
import { state } from '../stores/state';
import {
  metaPaScore,
  metaRevision,
  metaScore,
  normalizeMetaPosition,
} from './models';

export type RankedMetric = 'ca' | 'pa' | 'meta' | 'metapa';
export type RankPopulation = 'players' | 'staff';

type RankCache = {
  revision: number;
  classes: Map<number, string>;
  values: number[];
  limits?: number[];
};

const cache = new WeakMap<object, Map<string, RankCache>>();
const pending = new WeakMap<object, Set<string>>();
const rankVersion = ref(0);
const bands = [0.2, 0.4, 0.7, 1, 2, 5, 10, 15, 20, 30, 40, 50, 60, 70];
const versions = new Map<string, Ref<number>>();
function versionFor(population: RankPopulation, key: string) {
  const id = `${population}:${key}`;
  if (!versions.has(id)) versions.set(id, ref(0));
  return versions.get(id)!;
}

export function tableRankVersion(population: RankPopulation): number {
  if (window.api?.host !== 'wails') return rankVersion.value;
  const view = positionKey();
  return ['ca', 'pa', `meta:${view}`, `metapa:${view}`]
    .reduce((sum, key) => sum + versionFor(population, key).value, 0);
}
const HEAVY_METRICS = new Set<RankedMetric>(['meta', 'metapa']);
let domainRankDisabled = false;

const bandColors = [
  'text-emerald-300 font-extrabold', 'text-emerald-400', 'text-green-300',
  'text-green-400', 'text-green-500', 'text-green-600', 'text-lime-400',
  'text-lime-500', 'text-yellow-400', 'text-amber-400', 'text-orange-400',
  'text-orange-500', 'text-red-400', 'text-red-500',
];
const rankClass = (rank: number, total: number): string => {
  // Rank against the complete population. The first item remains "top 0.1%"
  // even when a small dataset has no literal 0.1-percent bucket.
  const percentile = ((rank - 1) / total) * 100;
  return bandColors[bands.findIndex(limit => percentile < limit)] ?? 'text-slate-400';
};

const resolvedColors = new Map<string, string>();

export function resolveTailwindColor(
  className: string,
  property: 'color' | 'backgroundColor' | 'borderColor' = 'color',
): string | null {
  if (typeof document === 'undefined') return null;
  const key = `${property}:${className}`;
  const cached = resolvedColors.get(key);
  if (cached) return cached;

  const probe = document.createElement('span');
  probe.className = `${className} fixed invisible pointer-events-none`;
  probe.setAttribute('aria-hidden', 'true');
  (document.body || document.documentElement).appendChild(probe);
  const value = getComputedStyle(probe)[property];
  probe.remove();
  if (!value) return null;
  resolvedColors.set(key, value);
  return value;
}

function rowsFor(population: RankPopulation): any[] {
  if (population === 'staff') return state.staff;
  // `state.players` is the visible/filterable subset. Never use it as a
  // percentile population: that would make the same player change colour when
  // the user switches to My Team or applies an analysis filter.
  return state.allPlayers;
}

function positionKey(position?: string | null): string {
  if (position === undefined || position === null || position === '') {
    return `view:${normalizeMetaPosition(state.metaViewPos) || ''}`;
  }
  return `pos:${normalizeMetaPosition(position) || String(position)}`;
}

function valueFor(metric: RankedMetric, row: any, position?: string | null): number | null {
  let value: unknown;
  switch (metric) {
    case 'ca':
      value = row?.ca;
      break;
    case 'pa':
      value = row?.pa;
      break;
    case 'meta':
      value = metaScore(row, position);
      break;
    case 'metapa':
      value = metaPaScore(row, position);
      break;
  }
  const number = Number(value);
  return value == null || value === '' || !Number.isFinite(number) ? null : number;
}

function rankData(
  metric: RankedMetric,
  population: RankPopulation,
  position?: string | null,
): RankCache {
  const rows = rowsFor(population);
  let byKey = cache.get(rows);
  if (!byKey) {
    byKey = new Map();
    cache.set(rows, byKey);
  }

  const key = HEAVY_METRICS.has(metric) ? `${metric}:${positionKey(position)}` : metric;
  const existing = byKey.get(key);
  if (existing?.revision === metaRevision) return existing;

  const values = rows
    .map((row) => valueFor(metric, row, position))
    .filter((value): value is number => value != null)
    .sort((a, b) => b - a);
  const classes = new Map<number, string>();
  values.forEach((value, index) => {
    if (!classes.has(value)) classes.set(value, rankClass(index + 1, values.length));
  });
  const result = { revision: metaRevision, classes, values };
  byKey.set(key, result);
  return result;
}

function cacheInfo(
  metric: RankedMetric,
  population: RankPopulation,
  position?: string | null,
): { rows: any[]; byKey: Map<string, RankCache>; key: string; existing?: RankCache } {
  const rows = rowsFor(population);
  let byKey = cache.get(rows);
  if (!byKey) {
    byKey = new Map();
    cache.set(rows, byKey);
  }
  const key = HEAVY_METRICS.has(metric) ? `${metric}:${positionKey(position)}` : metric;
  return { rows, byKey, key, existing: byKey.get(key) };
}

/**
 * Meta scores are intentionally computed in chunks. A synchronous rank build
 * would block the webview's UI thread for several seconds on a full-world dump,
 * even though only the first ~30 table rows are visible.
 */
function scheduleHeavyRank(
  metric: RankedMetric,
  population: RankPopulation,
  position: string | null | undefined,
): void {
  const info = cacheInfo(metric, population, position);
  if (info.existing?.revision === metaRevision) return;

  let keys = pending.get(info.rows);
  if (!keys) {
    keys = new Set();
    pending.set(info.rows, keys);
  }
  if (keys.has(info.key)) return;
  keys.add(info.key);

  const rows = info.rows;
  const revision = metaRevision;
  const values: number[] = [];
  let index = 0;
  const step = () => {
    // A new dump replaces the population. Stop spending CPU on the old one.
    if (rowsFor(population) !== rows) {
      keys?.delete(info.key);
      return;
    }
    // Keep each slice short enough that typing and scrolling remain responsive.
    const end = Math.min(rows.length, index + 350);
    for (; index < end; index++) {
      const value = valueFor(metric, rows[index], position);
      if (value != null) values.push(value);
    }
    if (index < rows.length) {
      window.setTimeout(step, 0);
      return;
    }

    keys?.delete(info.key);
    if (revision !== metaRevision) {
      // A preset changed while the build was running; do not publish a mixed
      // cache. The next render will schedule the current revision.
      return;
    }
    values.sort((a, b) => b - a);
    const classes = new Map<number, string>();
    values.forEach((value, valueIndex) => {
      if (!classes.has(value)) classes.set(value, rankClass(valueIndex + 1, values.length));
    });
    info.byKey.set(info.key, { revision, classes, values });
    rankVersion.value++;
  };
  window.setTimeout(step, 0);
}

function scheduleDomainRank(
  metric: RankedMetric,
  population: RankPopulation,
  position: string | null | undefined,
): void {
  const info = cacheInfo(metric, population, position);
  if (info.existing?.revision === metaRevision) return;
  let keys = pending.get(info.rows);
  if (!keys) {
    keys = new Set();
    pending.set(info.rows, keys);
  }
  if (keys.has(info.key)) return;
  keys.add(info.key);
  const rows = info.rows;
  const revision = metaRevision;
  const selectedPosition = normalizeMetaPosition(
    position === undefined || position === null || position === '' ? state.metaViewPos : position,
  );
  void window.api.domainRankValues!({
    metric,
    population,
    position: selectedPosition || '',
    bands,
  }).then((result) => {
    if (
      rowsFor(population) !== rows ||
      revision !== metaRevision ||
      !Array.isArray(result) ||
      !result.every((value) => typeof value === 'number' && Number.isFinite(value))
    ) return;
    info.byKey.set(info.key, { revision, classes: new Map(), values: [], limits: result });
    versionFor(population, info.key).value++;
  }).catch(() => {
    domainRankDisabled = true;
    rankVersion.value++;
  }).finally(() => {
    keys?.delete(info.key);
  });
}

/** CSS class for a value ranked against the complete player/staff population. */
export function metricValueColorClass(
  metric: RankedMetric,
  value: number | null | undefined,
  population: RankPopulation = 'players',
  position?: string | null,
): string {
  // Reading this ref makes the components that use this helper redraw when a
  // background rank build finishes.
  const number = Number(value);
  if (value == null || !Number.isFinite(number)) return '';
  const info = cacheInfo(metric, population, position);
  if (window.api?.host === 'wails') {
    versionFor(population, info.key).value;
    if (domainRankDisabled || !window.api.domainRankValues) return '';
    if (info.existing?.revision !== metaRevision) {
      scheduleDomainRank(metric, population, position);
      return '';
    }
    const limits = info.existing.limits;
    if (!limits?.length) return '';
    const index = limits.findIndex(limit => number >= limit);
    return index < 0 ? 'text-slate-400' : bandColors[index];
  }
  rankVersion.value;
  if (HEAVY_METRICS.has(metric) && info.existing?.revision !== metaRevision) {
    scheduleHeavyRank(metric, population, position);
    return '';
  }
  const data = info.existing?.revision === metaRevision
    ? info.existing
    : rankData(metric, population, position);
  const exact = data.classes.get(number);
  if (exact) return exact;
  let greater = 0;
  while (greater < data.values.length && data.values[greater] > number) greater++;
  return data.values.length ? rankClass(greater + 1, data.values.length) : '';
}

/** CSS class for a row's CA, PA, Meta or Meta PA value. */
export function metricColorClass(
  metric: RankedMetric,
  row: any,
  population: RankPopulation = 'players',
  position?: string | null,
): string {
  return metricValueColorClass(metric, valueFor(metric, row, position), population, position);
}

/** Same palette for canvas-based player cards. */
export function metricRankColor(
  metric: RankedMetric,
  value: number | null | undefined,
  population: RankPopulation = 'players',
  position?: string | null,
): string | null {
  const className = metricValueColorClass(metric, value, population, position);
  return resolveTailwindColor(className);
}

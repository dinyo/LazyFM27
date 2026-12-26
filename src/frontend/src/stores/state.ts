// Single reactive store. Views read from it and dispatch actions; the parsed
// dump is assigned here once, after the worker has finished and the adapter has
// normalized the reader's schema.
import { markRaw, reactive, shallowRef, toRaw, watch } from 'vue';
import { interestLevels, trialLabel } from '../lib/interest';
import { squadTeamGroup } from '../lib/my-player';
import { selectedNations } from '../lib/nationGroups';
import { playingTimeScore } from '../lib/playing-time';
import { NON_CONTRACT } from '../lib/contractTypes';
import {
  POS_RANK,
  caGrowth,
  clubLabel,
  isEu,
  isFree,
  isOnLoan,
  isRecruitableStaff,
  metaPaScore,
  metaPosition,
  metaScore,
  monthsUntil,
  normalizeMetaPosition,
  natsLabel,
  applyDomainResults,
  staffRoleKeys,
  statusFlags,
  metaRevision,
  valueBefore,
} from '../lib/models';

function sread(key: string, fallback: string): string {
  try {
    return localStorage.getItem(key) ?? fallback;
  } catch {
    return fallback;
  }
}

function jread<T>(key: string, fallback: T): T {
  try {
    const raw = localStorage.getItem(key);
    return raw == null ? fallback : (JSON.parse(raw) as T);
  } catch {
    try {
      localStorage.removeItem(key);
    } catch {
      /* storage may be unavailable */
    }
    return fallback;
  }
}

function jarr<T>(key: string, fallback: T[]): T[] {
  const value = jread<unknown>(key, fallback);
  return Array.isArray(value) ? (value as T[]) : fallback;
}

function ids(key: string): Set<number> {
  return new Set<number>(
    jarr<number>(key, [])
      .map(Number)
      .filter(Number.isSafeInteger)
      .filter((n) => n > 0),
  );
}

function jobj<T extends object>(key: string, fallback: T): T {
  const value = jread<unknown>(key, fallback);
  return value && typeof value === 'object' && !Array.isArray(value) ? (value as T) : fallback;
}

function intInRange(key: string, fallback: number, min: number, max: number): number {
  const n = parseInt(sread(key, String(fallback)), 10);
  return Number.isFinite(n) ? Math.max(min, Math.min(max, n)) : fallback;
}

function swrite(key: string, value: unknown): void {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    /* storage may be unavailable */
  }
}

function normalizeShortlistIds(values: Iterable<unknown>): Set<number> {
  return new Set(
    [...(values || [])]
      .map(Number)
      .filter(Number.isSafeInteger)
      .filter((id) => id > 0 && id <= 0xffffffff),
  );
}

function swriteRaw(key: string, value: string): void {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* storage may be unavailable */
  }
}

const FILTER_TAB_MODES = new Set(['players', 'staff', 'shortlist', 'myplayer']);
const FILTER_TAB_STORAGE_KEY = 'fm27ms_filter_tabs_v1';
let domainFilterScheduled = false;
const rowIndexes = new WeakMap<any[], Map<string, any>>();

/** Immutable dump arrays get one reusable index, not one allocation per click. */
export function rowsById(rows: any[]): Map<string, any> {
  rows = toRaw(rows);
  let index = rowIndexes.get(rows);
  if (!index) {
    index = new Map();
    for (const row of rows) index.set(String(row.id), row);
    rowIndexes.set(rows, index);
  }
  return index;
}

type FilterState = {
  [key: string]: any;
  search: string;
  nat: string;
  div: string;
  pos: string[];
  syncMetaFromPosition: boolean;
  posMinProf: number;
  ageMin: number;
  ageMax: number;
  caMin: number;
  caMax: number;
  paMin: number;
  paMax: number;
  heightMin: number;
  heightMax: number;
  foot: string;
  openMetaBounds: boolean;
  metaMin: number | null;
  metaMax: number | null;
  metaPaMin: number | null;
  metaPaMax: number | null;
  feeMin: number | null;
  feeMax: number | null;
  euOnly: boolean;
  ukIrelandOnly: boolean;
  overseasOnly: boolean;
  gender: string;
  setForReleaseOnly: boolean;
  notForSaleOnly: boolean;
  loanStatus: '' | 'loan' | 'notLoan';
  wonderkidOnly: boolean;
  transferStatus: string;
  contract: string;
  contractExpiry: string;
  contractTypes: string[];
  role: string;
  staffRole: string;
  recruitableOnly: boolean;
  wageMin: number | null;
  wageMax: number | null;
  valueMin: number | null;
  valueMax: number | null;
  shortlistOnly: boolean;
  myClubOnly: boolean;
  freeOnly: boolean;
  listedOnly: boolean;
  gameInterest: string;
  interestInTransfer: boolean;
  interestInLoan: boolean;
  growthMin: number | null;
  growthMax: number | null;
  newOnly: boolean;
  advF: Array<{ k: string; min: number | null; max: number | null }>;
  advStaffF: any[];
};

function createFilterDefaults(): FilterState {
  return {
    search: '',
    nat: '',
    div: '',
    pos: [],
    syncMetaFromPosition: false,
    posMinProf: 15,
    ageMin: 0,
    ageMax: 99,
    caMin: 0,
    caMax: 999,
    paMin: 0,
    paMax: 999,
    heightMin: 0,
    heightMax: 999,
    foot: '',
    openMetaBounds: true,
    metaMin: null,
    metaMax: null,
    metaPaMin: null,
    metaPaMax: null,
    feeMin: null,
    feeMax: null,
    euOnly: false,
    ukIrelandOnly: false,
    overseasOnly: false,
    gender: '',
    setForReleaseOnly: false,
    notForSaleOnly: false,
    loanStatus: '',
    wonderkidOnly: false,
    transferStatus: '',
    contract: '',
    contractExpiry: '',
    contractTypes: [],
    role: '',
    staffRole: '',
    recruitableOnly: true,
    wageMin: null,
    wageMax: null,
    valueMin: null,
    valueMax: null,
    shortlistOnly: false,
    myClubOnly: false,
    freeOnly: false,
    listedOnly: false,
    gameInterest: '',
    interestInTransfer: false,
    interestInLoan: false,
    growthMin: null,
    growthMax: null,
    newOnly: false,
    advF: [],
    advStaffF: [],
  };
}

const filterTabSnapshots = jobj<Record<string, unknown>>(FILTER_TAB_STORAGE_KEY, {});

export function savedMetaBounds(source: Record<string, unknown>) {
  const bound = (v: unknown, legacy: number) =>
    typeof v === 'number' && Number.isFinite(v) && (source.openMetaBounds === true || v !== legacy) ? v : null;
  return {
    metaMin: bound(source.metaMin, 0), metaMax: bound(source.metaMax, 99),
    metaPaMin: bound(source.metaPaMin, 0), metaPaMax: bound(source.metaPaMax, 99),
  };
}

function normalizeFilters(value: unknown): FilterState {
  const defaults = createFilterDefaults();
  if (!value || typeof value !== 'object' || Array.isArray(value)) return defaults;
  const source = value as Record<string, unknown>;
  const next = { ...defaults, ...source, ...savedMetaBounds(source) } as FilterState;
  next.loanStatus = source.loanStatus === 'loan' || source.loanStatus === 'notLoan'
    ? source.loanStatus
    : source.onLoanOnly === true ? 'loan' : '';
  delete (next as any).onLoanOnly;
  next.pos = Array.isArray(source.pos) ? source.pos.map(String) : defaults.pos;
  next.advF = Array.isArray(source.advF)
    ? source.advF
        .filter((item): item is { k: string; min: number | null; max: number | null } =>
          !!item && typeof item === 'object' && typeof (item as any).k === 'string')
        .map((item) => ({
          k: item.k,
          min: typeof item.min === 'number' && Number.isFinite(item.min) ? item.min : null,
          max: typeof item.max === 'number' && Number.isFinite(item.max) ? item.max : null,
        }))
    : [];
  next.advStaffF = [];
  return next;
}

let filterPersistTimer: ReturnType<typeof setTimeout> | null = null;
function persistFilterTab(mode = state.mode): void {
  if (!FILTER_TAB_MODES.has(mode)) return;
  filterTabSnapshots[mode] = {
    filters: JSON.parse(JSON.stringify(toRaw(state.filters))),
    metaViewPos: state.metaViewPos,
    histPeriod: state.histPeriod,
    sortKey: state.sortKey,
    sortDir: state.sortDir,
    secondarySorts: state.secondarySorts,
  };
  if (filterPersistTimer != null) clearTimeout(filterPersistTimer);
  filterPersistTimer = setTimeout(() => {
    filterPersistTimer = null;
    swrite(FILTER_TAB_STORAGE_KEY, filterTabSnapshots);
  }, 150);
}

function restoreFilterTab(mode: string): void {
  if (!FILTER_TAB_MODES.has(mode)) return;
  const stored = filterTabSnapshots[mode];
  const snapshot = stored && typeof stored === 'object' && !Array.isArray(stored)
    ? stored as Record<string, unknown>
    : {};
  Object.assign(state.filters, normalizeFilters(snapshot.filters ?? stored));
  state.metaViewPos = normalizeMetaPosition(snapshot.metaViewPos);
  if (typeof snapshot.histPeriod === 'string') state.histPeriod = snapshot.histPeriod;
  state.sortKey = typeof snapshot.sortKey === 'string' ? snapshot.sortKey : 'ca';
  state.sortDir = snapshot.sortDir === 1 ? 1 : -1;
  state.secondarySorts = normalizeSecondarySorts(snapshot.secondarySorts);
}

const initialSnapshot = filterTabSnapshots.players;
const initialSnapshotObject = initialSnapshot && typeof initialSnapshot === 'object' && !Array.isArray(initialSnapshot)
  ? initialSnapshot as Record<string, unknown>
  : {};
const initialFilters = normalizeFilters(initialSnapshotObject.filters ?? initialSnapshot);

function normalizeSecondarySorts(value: unknown): Array<{ key: string; dir: number }> {
  return Array.isArray(value) ? value.filter((item) =>
    item && typeof item.key === 'string' && (item.dir === 1 || item.dir === -1),
  ).map(({ key, dir }) => ({ key, dir })) : [];
}

export const state = reactive({
  mode: 'players',
  players: [] as any[],
  allPlayers: [] as any[],
  interestTrials: new Map<number, { transfer: string; loan: string }>(),
  interestKind: 'transfer' as 'transfer' | 'loan',
  staff: [] as any[],
  clubs: [] as any[],
  meta: {} as Record<string, any>,
  filtered: [] as any[],
  playerCount: 0,
  staffCount: 0,
  clubCount: 0,
  queryVersion: 0,
  remoteTotals: { players: 0, staff: 0, shortlist: 0, myplayer: 0 } as Record<string, number>,

  // Development history baseline for the Growth / Value-before columns.
  hist: null as null | {
    map: Map<number, [number | null, number | null, number | null, number | null, number | null]>;
    dates: string[];
    refIdx: number;
  },
  histPeriod: typeof initialSnapshotObject.histPeriod === 'string'
    ? initialSnapshotObject.histPeriod
    : sread('fm27ms_histperiod', 'last'),

  sortKey: typeof initialSnapshotObject.sortKey === 'string' ? initialSnapshotObject.sortKey : 'ca',
  sortDir: initialSnapshotObject.sortDir === 1 ? 1 : -1,
  secondarySorts: normalizeSecondarySorts(initialSnapshotObject.secondarySorts),
  // Snapshot records are immutable to the renderer. Detail patches replace
  // the selection, so Vue only needs to track the selected reference.
  selected: shallowRef<any>(null),
  shortlist: ids('fm27ms_shortlist'),
  bulkSelected: new Set<number>(),

  loading: false,
  loadProgress: 0,
  loadPhase: '',
  dataReady: false,
  filtersLoading: false,
  loadError: null as string | null,
  status: 'idle',
  dumpStamp: null as string | null,

  myTeam: 'all',
  myPlayerTeamFilter: jarr<string>('fm27ms_myplayer_team_filter', ['first']),
  hideCapa: false,
  hideMeta: false,
  genderPreference: sread('fm27ms_gender', 'both') as 'both' | 'men' | 'women',
  nameSort: sread('fm27ms_name_sort', 'first') === 'last' ? 'last' : 'first',
  role: sread('fm27ms_role', ''),
  compare: [] as number[],
  refYear: new Date().getFullYear(),
  refDoy: 183,
  wagePer: sread('fm27ms_wageper', 'w'),
  cur: sread('fm27ms_cur', '£'),
  // null is an intentional "no position" selection. Never revive the retired
  // global setting (often ST) when a tab is empty or has no saved selection.
  metaViewPos: normalizeMetaPosition(initialSnapshotObject.metaViewPos),

  xiTeamFilter: jarr<string>('fm27ms_xi_team_filter', ['first']),
  xiProfThreshold: intInRange('fm27ms_xi_prof_threshold', 15, 1, 20),
  xiIgnored: ids('fm27ms_xi_ignored'),
  xiHideLoan: sread('fm27ms_xi_hide_loan', 'false') === 'true',
  anTeamFilter: jarr<string>('fm27ms_an_team_filter', ['first']),
  anHideLoan: sread('fm27ms_an_hide_loan', 'false') === 'true',
  anGender: sread('fm27ms_an_gender', '') as '' | 'men' | 'women',
  anProfThreshold: intInRange('fm27ms_an_prof_threshold', 15, 1, 20),
  anCardSort: jobj('fm27ms_an_card_sort', { key: 'ca', dir: -1 }),
  vsTeamFilter: jarr<string>('fm27ms_vs_team_filter', ['first']),
  vsSorts: jobj<Record<string, unknown>>('fm27ms_vs_sorts', {}),
  vsColCfg: jread<unknown>('fm27ms_vs_cols', null),
  vsColW: jobj<Record<string, number>>('fm27ms_vs_colw', {}),
  // The previous default was persisted as "stack" even without a user choice.
  vsLayout: sread('fm27ms_vs_layout_v2', 'side') === 'stack' ? 'stack' : 'side',
  bestXiFormation: sread('fm27ms_xi_formation', '4-3-3'),
  xiCustomFormations: jobj<Record<string, any[]>>('fm27ms_xi_custom_formations', {}),

  profThreshold: intInRange('fm27ms_profthreshold', 15, 1, 20),
  vsProfThreshold: intInRange('fm27ms_vs_prof_threshold', 15, 1, 20),
  vsClubCounts: jobj<Record<string, number>>('fm27ms_vs_club_counts', {}),
  vsShortlistCounts: jobj<Record<string, number>>('fm27ms_vs_shortlist_counts', {}),

  // The active tab owns this object. It is snapshotted whenever a filter is
  // applied and restored when the user returns to the tab.
  filters: initialFilters,
});

function fold(s: string): string {
  return String(s ?? '')
    .normalize('NFD')
    .replace(/\p{M}/gu, '')
    .toLowerCase();
}

// Folded player text is immutable for the life of a dump. Caching it turns a
// per-keystroke normalize+regex+lowercase on every row into a cached includes().
function foldedSearch(p: any): string {
  return p._q ?? (p._q = fold((p.name || '') + '\u0000' + (p.club || '')));
}
function foldedNat(p: any): string {
  return p._natQ ?? (p._natQ = fold(`${(p.nat || []).join(' ')} ${natsLabel(p)}`));
}
function foldedDiv(p: any): string {
  return p._divQ ?? (p._divQ = fold(p.div || ''));
}
function foldedClub(p: any): string {
  return p._clubQ ?? (p._clubQ = fold(p.club || ''));
}
function foldedOwner(p: any): string {
  return p._ownerQ ?? (p._ownerQ = fold(p.ownerClub || ''));
}

const SORT_COLLATOR = new Intl.Collator('en');

export function proficiencyThreshold(value: unknown): number {
  const text = String(value ?? '').trim();
  if (!text) return 15;
  // Truncate via parseInt: 15.9 means 15, not 16.
  const parsed = Number.parseInt(text, 10);
  return Number.isFinite(parsed) ? Math.max(1, Math.min(20, parsed)) : 15;
}

/** Rank of a player's most defensive trained position (POS_RANK order). */
function bestPosRank(p: any): number {
  const prof = p.posProficiency;
  let list: string[];
  if (prof && Object.keys(prof).length) {
    const threshold = proficiencyThreshold(state.filters.posMinProf);
    list = Object.entries(prof)
      .filter(([, v]) => Number(v) >= threshold)
      .map(([pos]) => pos);
    if (!list.length) {
      const best = Object.entries(prof).sort((a, b) => Number(b[1]) - Number(a[1]))[0];
      list = best ? [best[0]] : [];
    }
  } else {
    list = p.posArr || [];
  }
  return list.length ? Math.min(...list.map((x) => POS_RANK[x] ?? 98)) : 99;
}

export function nameSortValue(name: unknown): string {
  const fullName = String(name ?? '').trim();
  if (state.nameSort !== 'last') return fullName;
  const words = fullName.split(/\s+/);
  return `${words[words.length - 1]} ${fullName}`;
}

function sortValue(p: any, key: string): number | string | null {
  switch (key) {
    case 'name':
      return nameSortValue(p.name);
    case 'age':
      return p._domain?.age ?? (p.birthYear ? state.refYear - p.birthYear - ((p.birthDoy || 0) > state.refDoy ? 1 : 0) : p.age ?? null);
    case 'ca':
    case 'pa':
    case 'value':
    case 'wage':
      return p[key] ?? null;
    case 'playingTimeHappiness':
      return playingTimeScore(p.playingTimeHappiness);
    case 'pos':
      return bestPosRank(p);
    case 'club':
      return clubLabel(p);
    case 'nat':
      return natsLabel(p);
    case 'eu':
      return isEu(p) ? 1 : 0;
    case 'meta_pos':
      return metaPosition(p);
    case 'meta':
      return metaScore(p);
    case 'metapa':
      return metaPaScore(p);
    case 'height':
      return p.height ?? null;
    case 'foot':
      return p.foot || null;
    case 'expires':
      return p.expires || null;
    case 'status':
      return statusFlags(p).join(', ');
    case 'growth':
      return caGrowth(p);
    case 'valueBefore':
      return valueBefore(p);
    case 'fee':
      return p.fee ?? null;
    default:
      if (key.startsWith('meta_pa_')) return metaPaScore(p, key.slice(8));
      if (key.startsWith('meta_')) return metaScore(p, key.slice(5));
      return p[key] ?? null;
  }
}

/** Write the shortlist set to app.sqlite on desktop, localStorage on legacy hosts. */
export function saveShortlist(): void {
  if (window.api?.host === 'wails' && window.api.saveShortlist) {
    void window.api.saveShortlist([...state.shortlist]).catch(() => undefined);
  } else {
    swrite('fm27ms_shortlist', [...state.shortlist]);
  }
  if (window.api?.host === 'wails' && window.api.queryRows) {
    applyFilters();
  } else if (state.mode === 'shortlist' || state.filters.shortlistOnly) {
    applyFilters();
  }
}

/** Restore the active player/staff filter set to its initial values. */
export function resetFilters(): void {
  const defaults = createFilterDefaults();
  Object.assign(state.filters, defaults);
  state.metaViewPos = null;
  applyFilters();
}

/** Persist the view settings the store reads at boot. */
export function persist(): void {
  swrite('fm27ms_myplayer_team_filter', [...state.myPlayerTeamFilter]);
  swrite('fm27ms_xi_team_filter', [...state.xiTeamFilter]);
  swrite('fm27ms_xi_prof_threshold', state.xiProfThreshold);
  swrite('fm27ms_xi_ignored', [...state.xiIgnored]);
  swrite("fm27ms_xi_hide_loan", state.xiHideLoan);
  swrite("fm27ms_an_hide_loan", state.anHideLoan);
  swriteRaw('fm27ms_xi_formation', state.bestXiFormation);
  swrite('fm27ms_xi_custom_formations', state.xiCustomFormations);
  swrite('fm27ms_an_team_filter', [...state.anTeamFilter]);
  swriteRaw('fm27ms_an_gender', state.anGender);
  swrite('fm27ms_an_prof_threshold', state.anProfThreshold);
  swrite('fm27ms_an_card_sort', state.anCardSort);
  swrite('fm27ms_vs_team_filter', [...state.vsTeamFilter]);
  swrite('fm27ms_vs_prof_threshold', state.vsProfThreshold);
  swrite('fm27ms_vs_sorts', state.vsSorts);
  swrite('fm27ms_vs_cols', state.vsColCfg);
  swrite('fm27ms_vs_colw', state.vsColW);
  swriteRaw('fm27ms_vs_layout_v2', state.vsLayout);
  swriteRaw('fm27ms_histperiod', state.histPeriod);
}

watch(
  () => [
    [...state.myPlayerTeamFilter].join(','),
    [...state.xiTeamFilter].join(','),
    state.xiProfThreshold,
    state.xiHideLoan,
    [...state.xiIgnored].join(','),
    state.bestXiFormation,
    JSON.stringify(state.xiCustomFormations),
    [...state.anTeamFilter].join(','),
    state.anGender,
    state.anProfThreshold,
    state.anHideLoan,
    JSON.stringify(state.anCardSort),
    [...state.vsTeamFilter].join(','),
    state.vsProfThreshold,
    JSON.stringify(state.vsSorts),
    JSON.stringify(state.vsColCfg),
    JSON.stringify(state.vsColW),
    state.vsLayout,
    state.histPeriod,
  ],
  persist,
);

export function refreshPresetViews(): void {
  if (!state.dataReady) return;
  if (window.api?.host === 'wails' && window.api.queryRows) {
    state.queryVersion++;
    const selectedId = state.selected?.id;
    if (selectedId != null && window.api.playersById) {
      void window.api.playersById([selectedId]).then((rows) => {
        const next = rows?.[String(selectedId)];
        if (next && String(state.selected?.id) === String(selectedId)) state.selected = next;
      }).catch(() => undefined);
    }
    if (FILTER_TAB_MODES.has(state.mode) && state.mode !== 'staff') applyFilters();
    return;
  }
  // Legacy/full-array hosts: a shallow list replacement wakes cached squad views.
  state.players = markRaw(state.players.slice());
  if (FILTER_TAB_MODES.has(state.mode) && state.mode !== 'staff') applyFilters();
}

export function remoteTableEnabled(): boolean {
  return window.api?.host === 'wails' && !!window.api?.queryRows;
}

/** Build the plain request object sent to the SQLite/Go window query. */
export function remoteRowsRequest(mode: string): Record<string, any> {
  const raw = state.filters;
  const filters = {
    ...raw,
    pos: [...raw.pos],
    contractTypes: [...raw.contractTypes],
    advF: raw.advF.map((item: any) => ({ ...item })),
    advStaffF: Array.isArray(raw.advStaffF) ? raw.advStaffF.map((item: any) => ({ ...item })) : [],
  };
  const trials: Record<string, any> = {};
  for (const [id, value] of state.interestTrials) trials[String(id)] = { ...value };
  return {
    mode,
    filters,
    sortKey: state.sortKey,
    sortDir: state.sortDir,
    secondarySorts: state.secondarySorts.map((rule) => ({ key: rule.key, dir: rule.dir })),
    metaViewPos: state.metaViewPos || '',
    genderPreference: state.genderPreference,
    hideCapa: state.hideCapa,
    myPlayerTeamFilter: [...state.myPlayerTeamFilter],
    shortlist: [...state.shortlist],
    interestTrials: trials,
    interestKind: state.interestKind,
  };
}

export function remoteRowsKey(mode: string): string {
  return `${mode}:${state.queryVersion}:${state.sortKey}:${state.sortDir}:${JSON.stringify(state.secondarySorts)}:${state.metaViewPos || ''}:${state.genderPreference}:${state.hideCapa}:${state.myPlayerTeamFilter.join(',')}`;
}

/** Filter and sort the active row set. On desktop this bumps a remote query version. */
export function applyFilters(): void {
  if (window.api?.host !== 'wails') {
    applyFiltersNow();
    return;
  }
  if (window.api.queryRows) {
    state.queryVersion++;
    return;
  }
  if (domainFilterScheduled) return;
  domainFilterScheduled = true;
  queueMicrotask(() => {
    domainFilterScheduled = false;
    if (state.dataReady && FILTER_TAB_MODES.has(state.mode)) applyFiltersNow();
  });
}

const listCache = new WeakMap<any[], Map<string, { key: string; sort: string; matched: any[]; rows: any[] }>>();
function applyFiltersNow(): void {
  const isStaff = state.mode === 'staff';
  const isShortlist = state.mode === 'shortlist';
  const isMyPlayer = state.mode === 'myplayer';
  // Read the array and the filter fields once, off the reactive proxies: each
  // proxied read inside a 20k-row loop costs far more than the comparison itself.
  const rows = toRaw(isStaff ? state.staff : state.players) as any[];
  const f = toRaw(state.filters);
  const { meta } = state;
  const shortlist = toRaw(state.shortlist);
  const cacheable = window.api?.host === 'wails' && !state.interestTrials.size;
  const cacheKey = cacheable ? JSON.stringify([
    f, state.metaViewPos, metaRevision, state.genderPreference, state.nameSort,
    state.hideCapa, state.histPeriod, state.myPlayerTeamFilter, meta.myClub, meta.myClubId,
    meta.myClubGender, (isShortlist || f.shortlistOnly) ? [...shortlist] : null,
  ]) : '';
  const sort = `${state.sortKey}:${state.sortDir}`;
  const cached = cacheable ? listCache.get(rows)?.get(state.mode) : undefined;
  if (cached?.key === cacheKey && cached.sort === sort) {
    state.filtered = cached.rows;
    persistFilterTab();
    return;
  }
  const matched = cached?.key === cacheKey ? cached.matched : filterRows(rows, f, isStaff, isShortlist, isMyPlayer);
  const out = sortRows(matched);
  state.filtered = markRaw(out);
  if (cacheable) {
    if (!listCache.has(rows)) listCache.set(rows, new Map());
    listCache.get(rows)!.set(state.mode, { key: cacheKey, sort, matched, rows: out });
  }
  persistFilterTab();
}

function filterRows(rows: any[], f: FilterState, isStaff: boolean, isShortlist: boolean, isMyPlayer: boolean): any[] {
  const { refYear, refDoy, meta } = state;
  const shortlist = toRaw(state.shortlist);
  const history = state.hist ? toRaw(state.hist) : null;
  const historyMap = history ? toRaw(history.map) : null;
  const interestTrials = toRaw(state.interestTrials);
  const interestKind = state.interestKind;
  const q = fold(f.search.trim());
  const nat = fold(f.nat.trim());
  const matchesNation = selectedNations(f);
  const div = fold(f.div.trim());
  const wantMeta = !isStaff && (f.metaMin != null || f.metaMax != null);
  const wantMetaPa = !isStaff && !state.hideCapa && (f.metaPaMin != null || f.metaPaMax != null);
  const developmentEnabled =
    !isStaff &&
    !state.hideCapa &&
    !!history &&
    history.dates.length >= 2 &&
    !!historyMap?.size;
  const threshold = proficiencyThreshold(f.posMinProf);
  const myClubOnly = !isStaff && (f.myClubOnly || isMyPlayer);
  const myClub = myClubOnly ? fold(state.meta.myClub || '') : '';
  const myClubId = Number(state.meta.myClubId);
  const myPlayerTeams = new Set<string>(
    (Array.isArray(state.myPlayerTeamFilter) ? state.myPlayerTeamFilter : ['first'])
      .filter((group) => group === 'first' || group === 'res' || group === 'youth'),
  );
  const ownRows = myClubOnly
    ? rows.filter((p) => {
        if (meta.myClubGender != null && Number(p.gender || 0) !== Number(meta.myClubGender)) return false;
        const ids = [p.clubId, p.ownerClubId]
          .map(Number)
          .filter((id) => Number.isSafeInteger(id) && id > 0);
        if (myClubId > 0 && ids.length) return ids.includes(myClubId);
        return !!myClub && (foldedClub(p) === myClub || foldedOwner(p) === myClub);
      })
    : rows;
  const hasKnownMyPlayerTeam = isMyPlayer && ownRows.some((p) => squadTeamGroup(p, meta) !== null);
  const expiry = f.contractExpiry || (f.contract.startsWith('exp') ? f.contract : '');
  const contractMax = ({ exp1: 1, exp3: 3, exp6: 6, exp12: 12 } as Record<string, number>)[expiry] ?? 0;
  const nonContract = f.contractTypes?.includes(NON_CONTRACT);
  const expired = f.contractTypes?.includes('expired');
  const checkExpiry = contractMax > 0 || expiry === 'expired';
  const selectedInterest = !isStaff && state.interestTrials.size && interestLevels.includes(f.gameInterest)
    ? f.gameInterest : '';
  const checkInterest = !isStaff && !isMyPlayer && state.interestTrials.size > 0 &&
    (f.interestInTransfer || f.interestInLoan);
  const gender = !isStaff
    ? f.gender || (state.genderPreference === 'men' ? 'm' : state.genderPreference === 'women' ? 'v' : '')
    : '';
  const inRange = (value: unknown, minimum: unknown, maximum: unknown): boolean => {
    if (minimum == null && maximum == null) return true;
    if (value == null) return false;
    const number = Number(value);
    return Number.isFinite(number) &&
      (minimum == null || number >= Number(minimum)) &&
      (maximum == null || number <= Number(maximum));
  };
  const attributeValue = (player: any, key: string): unknown =>
    player.attrs?.[key] ?? player[key ? key[0].toLowerCase() + key.slice(1) : key];

  return ownRows.filter((p: any) => {
    const name = typeof p.name === 'string' ? p.name.trim() : '';
    if (!name || name === '?') return false;
    if (!isStaff && (f.shortlistOnly || isShortlist) && !shortlist.has(p.id)) return false;
    if (developmentEnabled && f.newOnly) {
      const historyPoint = historyMap?.get(Number(p.id));
      if (!(historyPoint?.[4] != null && historyPoint[4] > (history?.refIdx ?? -1))) return false;
    }
    if (q && !foldedSearch(p).includes(q)) return false;
    const age = p._domain?.age ?? (p.birthYear
      ? refYear - p.birthYear - ((p.birthDoy || 0) > refDoy ? 1 : 0)
      : p.age);
    if (age != null && (age < f.ageMin || age > f.ageMax)) return false;
    if ((p.ca ?? 0) < f.caMin || (p.ca ?? 0) > f.caMax) return false;
    if ((p.pa ?? 0) < f.paMin || (p.pa ?? 0) > f.paMax) return false;
    if (!isStaff && !inRange(p.height, f.heightMin > 0 ? f.heightMin : null, f.heightMax < 999 ? f.heightMax : null)) return false;
    if (!isStaff && f.foot) {
      const foot = String(p.foot ?? '').trim().toLowerCase();
      if (f.foot === 'both' ? !['both', 'beide'].includes(foot) :
        f.foot === 'left' ? !['left', 'links', 'both', 'beide'].includes(foot) :
        !['right', 'rechts', 'both', 'beide'].includes(foot)) return false;
    }
    if (!isStaff && !inRange(p.value, f.valueMin, f.valueMax)) return false;
    if (!isStaff && !inRange(p.fee, f.feeMin, f.feeMax)) return false;
    if (!inRange(p.wage, f.wageMin, f.wageMax)) return false;
    if (!isStaff && f.advF.some((criterion) =>
      !inRange(attributeValue(p, criterion.k), criterion.min, criterion.max))) return false;
    if (wantMeta && !inRange(metaScore(p), f.metaMin, f.metaMax)) return false;
    if (wantMetaPa && !inRange(metaPaScore(p), f.metaPaMin, f.metaPaMax)) return false;
    if (developmentEnabled && (f.growthMin != null || f.growthMax != null)) {
      const growth = caGrowth(p);
      if (growth == null || (f.growthMin != null && growth < f.growthMin) || (f.growthMax != null && growth > f.growthMax)) return false;
    }
    if (nat && !foldedNat(p).includes(nat)) return false;
    if (div && !foldedDiv(p).includes(div)) return false;
    if (f.freeOnly && !isFree(p)) return false;
    if (f.listedOnly && !p.listed && !p.loanListed) return false;
    if (f.setForReleaseOnly && !p.setForRelease) return false;
    if (f.notForSaleOnly && !p.notForSale) return false;
    if (!isStaff && f.loanStatus === 'loan' && !isOnLoan(p)) return false;
    if (!isStaff && f.loanStatus === 'notLoan' && isOnLoan(p)) return false;
    if (checkInterest || selectedInterest) {
      const result = interestTrials.get(p.id);
      if (checkInterest && !(f.interestInTransfer && trialLabel(result?.transfer) === 'Interested') &&
          !(f.interestInLoan && trialLabel(result?.loan) === 'Interested')) return false;
      if (selectedInterest && trialLabel(result?.[interestKind]) !== selectedInterest) return false;
    }
    if (f.euOnly && !isEu(p)) return false;
    if (!matchesNation(p)) return false;
    if (gender === 'm' && p.gender === 1) return false;
    if (gender === 'v' && p.gender !== 1) return false;
    if (f.transferStatus === 'sale' && !p.listed) return false;
    if (f.transferStatus === 'loan' && !p.loanListed) return false;
    if (f.transferStatus === 'any' && !p.listed && !p.loanListed) return false;
    if (f.contract === 'free' && !isFree(p)) return false;
    if (nonContract || expired || checkExpiry) {
      const matchesType = nonContract && p.contractType === NON_CONTRACT;
      const m = checkExpiry || (expired && !matchesType)
        ? (p._domain?.monthsUntil !== undefined ? p._domain.monthsUntil : monthsUntil(p.expires)) : null;
      if ((nonContract || expired) && !matchesType && !(expired && m != null && m < 0)) return false;
      if (checkExpiry && (m == null || (expiry === 'expired' ? m >= 0 : m < 0 || m > contractMax))) return false;
    }
    if (isStaff && f.staffRole && !staffRoleKeys(p).includes(f.staffRole)) return false;
    if (isStaff && f.recruitableOnly && !isRecruitableStaff(p)) return false;
    if (isMyPlayer) {
      const group = squadTeamGroup(p, meta);
      // Some older FM27 dumps do not expose teamType at all. If no own-club
      // row has usable team data, keep those rows in the default First team
      // view instead of rendering an empty tab.
      if (group === null && (hasKnownMyPlayerTeam || !myPlayerTeams.has('first'))) return false;
      if (group !== null && !myPlayerTeams.has(group)) return false;
    }
    if (f.pos.length) {
      const prof = p.posProficiency;
      const hasProf = !!(prof && Object.keys(prof).length);
      const pass = hasProf
        ? f.pos.some((pos: string) => (prof[pos] ?? 0) >= threshold)
        : (p.posArr || []).some((pos: string) => f.pos.includes(pos));
      if (!pass) return false;
    }
    return true;
  });

}

function sortRows(out: any[]): any[] {
  if (state.sortKey !== 'sl') {
    const key = state.sortKey;
    const dir = state.sortDir;
    // CA and PA have few distinct values. Keep ties in snapshot order and
    // sort only the distinct scores, including negative potential ratings.
    if (key === 'ca' || key === 'pa') {
      const groups = new Map<number, any[]>();
      const missing: any[] = [];
      for (const row of out) {
        const score = row[key];
        if (score == null) {
          missing.push(row);
          continue;
        }
        const group = groups.get(score);
        if (group) group.push(row);
        else groups.set(score, [row]);
      }
      const sorted: any[] = [];
      for (const score of [...groups.keys()].sort((a, b) => (a - b) * dir)) {
        for (const row of groups.get(score)!) sorted.push(row);
      }
      return sorted.concat(missing);
    }
    const keys = out.map((p) => sortValue(p, key));
    const idx = out.map((_: any, i: number) => i);
    idx.sort((a, b) => {
      const va = keys[a];
      const vb = keys[b];
      if (va == null && vb == null) return 0;
      if (va == null) return 1;
      if (vb == null) return -1;
      if (typeof va === 'number' && typeof vb === 'number') return (va - vb) * dir;
      return SORT_COLLATOR.compare(String(va), String(vb)) * dir;
    });
    out = idx.map((i) => out[i]);
  }
  return out;
}

watch(
  () => state.mode,
  (mode, previousMode) => {
    if (FILTER_TAB_MODES.has(previousMode)) persistFilterTab(previousMode);
    // Club, analysis, Best XI, profile and settings do not use the player
    // result set. Avoid scanning/sorting every player just because the user
    // changed to one of those tabs.
    state.filtersLoading = false;
    if (!FILTER_TAB_MODES.has(mode)) return;

    restoreFilterTab(mode);
    if (mode !== 'staff') {
      const previousHistory = state.hist;
      void loadHistory().then(() => {
        if (state.mode === mode && state.hist !== previousHistory) applyFilters();
      });
    }
    applyFilters();
  },
);

/** Clear loaded data and errors. Saved view preferences are left alone. */
export function resetData(): void {
  state.players = [];
  state.allPlayers = [];
  state.interestTrials.clear();
  state.staff = [];
  state.clubs = [];
  state.meta = {};
  state.filtered = [];
  state.playerCount = 0;
  state.staffCount = 0;
  state.clubCount = 0;
  state.remoteTotals = { players: 0, staff: 0, shortlist: 0, myplayer: 0 };
  state.hist = null;
  state.selected = null;
  state.shortlist = new Set<number>();
  saveShortlist();
  state.bulkSelected = new Set<number>();
  state.compare = [];
  state.loading = false;
  state.loadProgress = 0;
  state.loadPhase = '';
  state.loadError = null;
  state.status = 'idle';
  state.dumpStamp = null;
}

/** Load the history baseline used by the Growth / Value-before columns. Never throws. */
let historyLoad: {
  saveName: string; manager: string; period: string; players: any[]; promise: Promise<void>;
} | null = null;

export function loadHistory(): Promise<void> {
  const saveName = String(state.meta.saveName || '');
  const manager = state.meta.manager || '';
  const period = state.histPeriod;
  const players = toRaw(state.players);
  if (historyLoad && historyLoad.saveName === saveName && historyLoad.manager === manager && historyLoad.period === period && historyLoad.players === players) {
    return historyLoad.promise;
  }
  const current = () => String(state.meta.saveName || '') === saveName && (state.meta.manager || '') === manager &&
    state.histPeriod === period && toRaw(state.players) === players;
  const promise = loadHistoryInternal(saveName, manager, current);
  historyLoad = { saveName, manager, period, players, promise };
  return promise;
}

async function loadHistoryInternal(saveName: string, manager: string, current: () => boolean): Promise<void> {
  if (window.api?.host === 'wails' && window.api.syncSnapshotHistory) {
    try {
      const result = await window.api.syncSnapshotHistory!({
        saveName,
        manager,
        period: state.histPeriod,
        gameDate: state.meta.gameDate || null,
      });
      if (!current()) return;
      state.hist = {
        map: new Map(),
        dates: Array.isArray(result?.dates) ? result.dates : [],
        refIdx: Number(result?.refIdx) || 0,
      };
    } catch {
      if (!current()) return;
      state.hist = null;
    }
    return;
  }
  if (!window.api?.historyDeltas || !state.meta.manager) {
    state.hist = null;
    await syncDomainHistory(current);
    return;
  }
  try {
    const { dates } = await window.api.historyDeltas(saveName, manager || 'default');
    if (!current()) return;
    if (!Array.isArray(dates) || dates.length < 2) {
      state.hist = { map: new Map(), dates: dates || [], refIdx: 0 };
      await syncDomainHistory(current);
      return;
    }
    let ref = dates[0];
    if (state.histPeriod === 'last') ref = dates[dates.length - 2];
    else if (state.histPeriod !== 'all') {
      const now = new Date(state.meta.gameDate || Date.now());
      const target = new Date(now);
      if (state.histPeriod === 'm6') target.setMonth(target.getMonth() - 6);
      else if (state.histPeriod === 'y1') target.setFullYear(target.getFullYear() - 1);
      else if (state.histPeriod === 'season') target.setMonth(target.getMonth() < 6 ? 6 : 0, 1);
      const targetText = target.toISOString().slice(0, 10);
      ref = dates.find((date) => date >= targetText) || dates[0];
    }
    const { p } = await window.api.historyDeltas(saveName, manager || 'default', ref);
    if (!current()) return;
    const map = new Map<number, [number | null, number | null, number | null, number | null, number | null]>(
      Object.entries(p || {}).map(([uid, v]) => [Number(uid), v as any]),
    );
    state.hist = { map, dates, refIdx: Math.max(0, dates.indexOf(ref)) };
    await syncDomainHistory(current);
  } catch {
    if (!current()) return;
    state.hist = null;
    await syncDomainHistory(current);
  }
}

let historySync: Promise<void> = Promise.resolve();
async function syncDomainHistory(current: () => boolean): Promise<void> {
  if (window.api?.host !== 'wails' || !window.api.setDomainHistory) return;
  if (window.api.syncSnapshotHistory) return;
  const hist = state.hist ? toRaw(state.hist) : null;
  const enabled = !!hist && hist.dates.length >= 2 && hist.map.size > 0;
  historySync = historySync.then(async () => {
    if (!current()) return;
    try {
      const updates = await window.api.setDomainHistory!({
        enabled,
        map: enabled ? Object.fromEntries(hist!.map) : {},
      });
      if (current()) {
        applyDomainResults(updates);
        listCache.delete(toRaw(state.players));
      }
    } catch {
      // History is optional; a failed baseline must not block list rendering.
    }
  });
  await historySync;
}

let activeLoad: Promise<boolean> | null = null;

/** Open the SQLite snapshot and expose only small metadata to the store. */
export function loadDump(force = false, recordHistory = true): Promise<boolean> {
  if (!force && state.dataReady) return Promise.resolve(true);
  if (activeLoad) return activeLoad;
  const request = window.api?.prepareSnapshot
    ? loadRemoteSnapshot(recordHistory)
    : Promise.resolve(false);
  activeLoad = request;
  void request.then(
    () => { if (activeLoad === request) activeLoad = null; },
    () => { if (activeLoad === request) activeLoad = null; },
  );
  return request;
}

async function loadRemoteSnapshot(recordHistory: boolean): Promise<boolean> {
  state.loading = true;
  state.loadProgress = 0;
  state.loadPhase = 'Opening snapshot database';
  state.loadError = null;
  state.status = 'reading';
  try {
    const prepared = await window.api.prepareSnapshot!(window.__lazyfmDomainPreset);
    if (!prepared?.meta) throw new Error('The snapshot database did not return metadata.');
    state.loadPhase = 'Preparing player rows';
    state.players = markRaw([]);
    state.allPlayers = markRaw([]);
    state.staff = markRaw([]);
    state.clubs = markRaw([]);
    state.filtered = [];
    state.meta = markRaw(prepared.meta || {});
    state.playerCount = Number(prepared.counts?.players) || 0;
    state.staffCount = Number(prepared.counts?.staff) || 0;
    state.clubCount = Number(prepared.counts?.clubs) || 0;
    state.remoteTotals = { players: 0, staff: 0, shortlist: 0, myplayer: 0 };
    state.interestTrials.clear();
    state.hist = null;
    state.bulkSelected = new Set<number>();
    state.selected = null;
    try {
      const stored = await window.api.loadShortlist!();
      // app.sqlite is the single source of truth. Do not resurrect a stale
      // localStorage shortlist after ClearData or on a fresh installation.
      state.shortlist = new Set(
        (Array.isArray(stored) ? stored : [])
          .map(Number)
          .filter((id) => Number.isSafeInteger(id) && id > 0),
      );
      try { localStorage.removeItem('fm27ms_shortlist'); } catch { /* storage unavailable */ }
    } catch {
      state.shortlist = new Set<number>();
    }
    if (state.meta.gameDate) {
      const d = new Date(String(state.meta.gameDate) + 'T00:00:00');
      state.refYear = state.meta.gameYear || d.getFullYear();
      state.refDoy = Math.floor((d.getTime() - new Date(d.getFullYear(), 0, 0).getTime()) / 864e5);
    } else if (state.meta.gameYear) {
      state.refYear = state.meta.gameYear;
    }
    state.dumpStamp = prepared.key || null;
    state.status = 'ready';
    state.dataReady = true;
    state.loadProgress = 1;
    state.loadPhase = 'Snapshot ready';
    state.loadError = null;
    historyLoad = null;
    applyFilters();
    if (recordHistory && window.api.recordSnapshotHistory) {
      void window.api.recordSnapshotHistory!()
        .catch(() => undefined)
        .then(() => loadHistory())
        .then(() => applyFilters());
    } else {
      void loadHistory().then(() => applyFilters());
    }
    return true;
  } catch (err) {
    state.status = 'error';
    state.loadError = err instanceof Error ? err.message : String(err);
    return false;
  } finally {
    state.loading = false;
  }
}

/** Read the active FM27 Scouting > Shortlist session and merge its UIDs. */
export async function loadGameShortlist(): Promise<number> {
  const result = await window.api.loadGameShortlist();
  if (!result?.ok) throw new Error(result?.error || 'Could not read the game shortlist.');

  const idsFromGame = normalizeShortlistIds(result.ids || []);
  if (!idsFromGame.size) throw new Error('The game shortlist was empty or could not be validated.');

  const merged = normalizeShortlistIds([...state.shortlist, ...idsFromGame]);
  state.shortlist = merged;
  state.meta = {
    ...state.meta,
    gameShortlist: [...idsFromGame],
    gameShortlistFound: true,
    gameShortlistLoadedAt: new Date().toISOString(),
    gameShortlistGameVersion: result.gameVersion || null,
  };

  // A saved dump intentionally omits some unlinked players until they are
  // shortlisted. Rebuild the visible player array so imported game IDs appear
  // immediately, without requiring another full memory scan.
  if (state.allPlayers.length) {
    state.players = markRaw(state.allPlayers.filter(
      (p) => p.club || p.worldRep !== 0xffff || merged.has(Number(p.id)),
    ));
  }
  saveShortlist();
  applyFilters();
  return idsFromGame.size;
}

<script setup lang="ts">
import UiInput from './ui/UiInput.vue';
import AutocompleteInput from './AutocompleteInput.vue';
import ContractTypeFilter from './ContractTypeFilter.vue';
import { contractExpiryDraft, contractTypesDraft, supportedContractTypes } from '../lib/contractTypes';
import { nationOptions } from '../lib/nationGroups';
import { interestLevels } from '../lib/interest';
import UiCheckbox from './ui/UiCheckbox.vue';
import UiSelect from './ui/UiSelect.vue';
import UiButton from './ui/UiButton.vue';
import UiIcon from './ui/UiIcon.vue';
import { computed, onBeforeUnmount, onDeactivated, reactive, ref, watch } from 'vue';
import { activeWatch } from '../lib/activeWatch';
import { state, applyFilters, loadHistory, savedMetaBounds } from '../stores/state';
import {
  META_POSITIONS,
  natsLabel,
  normalizeMetaPosition,
  staffRoleKeys,
} from '../lib/models';

// Pitch node layout (viewBox 0 0 100 104).
const POSITIONS: Array<{ code: string; x: number; y: number }> = [
  { code: 'GK', x: 50, y: 93 },
  { code: 'DR', x: 76, y: 78 },
  { code: 'DC', x: 50, y: 80 },
  { code: 'DL', x: 24, y: 78 },
  { code: 'WBR', x: 89, y: 64 },
  { code: 'WBL', x: 11, y: 64 },
  { code: 'DM', x: 50, y: 57 },
  { code: 'MR', x: 89, y: 42 },
  { code: 'MC', x: 50, y: 42 },
  { code: 'ML', x: 11, y: 42 },
  { code: 'AMR', x: 83, y: 24 },
  { code: 'AMC', x: 50, y: 24 },
  { code: 'AML', x: 17, y: 24 },
  { code: 'ST', x: 50, y: 9 },
];

const props = defineProps<{ mode: 'players' | 'myplayer' | 'shortlist' | 'staff' }>();
activeWatch(watch(() => state.interestKind, () => {
  applyFilters();
}));
const f = state.filters;
type SavedFilter = { name: string; filters: Record<string, unknown>; metaViewPos: string | null; histPeriod?: string };
const savedFilters = ref<SavedFilter[]>([]);
const selectedPreset = ref('');
const advancedOpen = ref(false);
type AttributeFilterDraft = { k: string; min: string; max: string };
const staffMode = computed(() => props.mode === 'staff');
const sidebarRanges = computed(() => [
  { label: 'Age', min: 'ageMin', max: 'ageMax', visible: true },
  { label: 'Meta', min: 'metaMin', max: 'metaMax', visible: !staffMode.value && !state.hideMeta },
  { label: 'PA Meta', min: 'metaPaMin', max: 'metaPaMax', visible: !staffMode.value && !state.hideMeta && !state.hideCapa },
] as const);

const PLAYER_ATTRIBUTE_SECTIONS = [
  { label: 'Goalkeeping', keys: ['AerialReach', 'CommandOfArea', 'Communication', 'Eccentricity', 'FirstTouch', 'Handling', 'Kicking', 'OneOnOnes', 'Passing', 'Punching', 'Reflexes', 'RushingOut', 'Throwing', 'Technique'] },
  { label: 'Technical', keys: ['Crossing', 'Dribbling', 'Finishing', 'FirstTouch', 'Heading', 'LongShots', 'Marking', 'Passing', 'Tackling', 'Technique'] },
  { label: 'Mental', keys: ['Aggression', 'Anticipation', 'Bravery', 'Composure', 'Concentration', 'Decisions', 'Determination', 'Flair', 'Leadership', 'OffTheBall', 'Positioning', 'Teamwork', 'Vision', 'WorkRate'] },
  { label: 'Physical', keys: ['Acceleration', 'Agility', 'Balance', 'JumpingReach', 'NaturalFitness', 'Pace', 'Stamina', 'Strength'] },
  { label: 'Set pieces', keys: ['Corners', 'FreeKicks', 'PenaltyTaking', 'LongThrows'] },
  { label: 'Hidden', keys: ['Consistency', 'ImportantMatches', 'Versatility', 'InjuryProneness', 'Dirtiness'] },
  { label: 'Personality', keys: ['Ambition', 'Professionalism', 'Loyalty', 'Pressure', 'Temperament', 'Sportsmanship', 'Adaptability', 'Controversy'] },
];
const allKnownAttributeKeys = new Set(PLAYER_ATTRIBUTE_SECTIONS.flatMap((section) => section.keys));
const attributeOptions = computed(() => {
  const sample = (staffMode.value ? state.staff : state.players).find((row) =>
    row?.attrs && typeof row.attrs === 'object' && Object.keys(row.attrs).length,
  );
  const attributes = sample?.attrs && typeof sample.attrs === 'object' ? sample.attrs : {};
  return Object.keys(attributes)
    .filter((key) => typeof attributes[key] === 'number')
    .sort((a, b) => a.localeCompare(b));
});
const attributeGroups = computed(() => {
  const grouped = PLAYER_ATTRIBUTE_SECTIONS.map((section) => ({
    label: section.label,
    keys: section.keys,
  }));
  const ungrouped = attributeOptions.value.filter((key) => !allKnownAttributeKeys.has(key));
  if (ungrouped.length) grouped.push({ label: 'Other', keys: ungrouped });
  return grouped;
});
const attributeLabels: Record<string, string> = {
  Acceleration: 'Acceleration', Agility: 'Agility', Anticipation: 'Anticipation',
  Balance: 'Balance', Bravery: 'Bravery', Composure: 'Composure', Concentration: 'Concentration',
  Crossing: 'Crossing', Decisions: 'Decisions', Dribbling: 'Dribbling', Finishing: 'Finishing',
  FirstTouch: 'First touch', Heading: 'Heading', Marking: 'Marking', Passing: 'Passing',
  Pace: 'Pace', Positioning: 'Positioning', Stamina: 'Stamina', Strength: 'Strength',
  Tackling: 'Tackling', Technique: 'Technique', Vision: 'Vision', WorkRate: 'Work rate',
};
const attributeLabel = (key: string) => attributeLabels[key] || key.replace(/([a-z])([A-Z])/g, '$1 $2');

function attributeDraftsFrom(value: unknown): AttributeFilterDraft[] {
  const criteria = Array.isArray(value) ? value : [];
  const saved = new Map<string, any>(
    criteria
      .filter((item: any) => item && typeof item.k === 'string')
      .map((item: any) => [item.k, item]),
  );
  const keys = new Set([
    ...allKnownAttributeKeys,
    ...attributeOptions.value,
    ...saved.keys(),
  ]);
  return [...keys].map((key) => {
    const range = saved.get(key);
    return {
      k: key,
      min: range?.min == null ? '0' : String(range.min),
      max: range?.max == null ? '20' : String(range.max),
    };
  });
}

function attributeDraft(key: string): AttributeFilterDraft {
  let draft = filters.advF.find((item) => item.k === key);
  if (!draft) {
    draft = { k: key, min: '0', max: '20' };
    filters.advF.push(draft);
  }
  return draft;
}

function presetStorageKey(): string {
  return `fm27ms_filter_presets_${state.mode}`;
}

function readSavedFilters(): SavedFilter[] {
  try {
    const stored = localStorage.getItem(presetStorageKey());
    // Preserve the old single-preset store for the Players tab only.
    const value = JSON.parse(
      stored ?? (state.mode === 'players' ? localStorage.getItem('fm27ms_filter_presets') || '[]' : '[]'),
    );
    return Array.isArray(value) ? value.filter((item) => item && typeof item.name === 'string' && item.filters) : [];
  } catch {
    return [];
  }
}

function persistSavedFilters(): void {
  try {
    localStorage.setItem(presetStorageKey(), JSON.stringify(savedFilters.value));
  } catch {
    /* storage may be unavailable */
  }
}

savedFilters.value = readSavedFilters();

// Local fields keep typing cheap. commit() writes them into the store's filter
// object (the shape applyFilters reads) and re-applies filters, debounced so a
// keystroke does not re-filter thousands of rows.
const filters = reactive({
  search: String(f.search ?? ''),
  pos: Array.isArray(f.pos) ? [...f.pos] : ([] as string[]),
  posMinProf: String(f.posMinProf ?? 15),
  ageMin: String(f.ageMin ?? 0),
  // 999 / 99 are "no upper bound" sentinels; show an empty box instead.
  ageMax: f.ageMax === 99 ? '' : String(f.ageMax ?? ''),
  heightMin: String(f.heightMin ?? 0),
  heightMax: f.heightMax === 999 ? '' : String(f.heightMax ?? ''),
  caMin: String(f.caMin ?? 0),
  caMax: f.caMax === 999 ? '' : String(f.caMax ?? ''),
  paMin: String(f.paMin ?? 0),
  paMax: f.paMax === 999 ? '' : String(f.paMax ?? ''),
  metaMin: String(f.metaMin ?? ''),
  metaMax: String(f.metaMax ?? ''),
  metaPaMin: String(f.metaPaMin ?? ''),
  metaPaMax: String(f.metaPaMax ?? ''),
  foot: String(f.foot ?? ''),
  valueMin: f.valueMin == null ? '' : String(f.valueMin),
  valueMax: f.valueMax == null ? '' : String(f.valueMax),
  feeMin: f.feeMin == null ? '' : String(f.feeMin),
  feeMax: f.feeMax == null ? '' : String(f.feeMax),
  wageMin: f.wageMin == null ? '' : String(f.wageMin),
  wageMax: f.wageMax == null ? '' : String(f.wageMax),
  nat: String(f.nat ?? ''),
  div: String(f.div ?? ''),
  gender: String(f.gender ?? ''),
  transferStatus: String(f.transferStatus || (f.listedOnly ? 'any' : '')),
  contract: f.contract === 'free' || f.freeOnly ? 'free' : '',
  contractExpiry: contractExpiryDraft(f),
  contractTypes: contractTypesDraft(f),
  staffRole: String(f.staffRole ?? ''),
  euOnly: Boolean(f.euOnly),
  ukIrelandOnly: Boolean(f.ukIrelandOnly),
  overseasOnly: Boolean(f.overseasOnly),
  recruitableOnly: f.recruitableOnly !== false,
  shortlistOnly: Boolean(f.shortlistOnly),
  myClubOnly: Boolean(f.myClubOnly),
  freeOnly: false,
  listedOnly: false,
  setForReleaseOnly: Boolean(f.setForReleaseOnly),
  notForSaleOnly: Boolean(f.notForSaleOnly),
  loanStatus: f.loanStatus || ((f as any).onLoanOnly ? 'loan' : ''),
  gameInterest: String(f.gameInterest ?? ''),
  growthMin: f.growthMin == null ? '' : String(f.growthMin),
  growthMax: f.growthMax == null ? '' : String(f.growthMax),
  newOnly: Boolean(f.newOnly),
  advF: attributeDraftsFrom(f.advF),
});

// Store-driven controls outside this sidebar (for example filter chips) can
// change any filter. Keep every local input draft aligned before a later commit.
function readDraftFromStore() {
  return {
    search: String(f.search ?? ''),
    pos: Array.isArray(f.pos) ? [...f.pos] : [],
    posMinProf: String(f.posMinProf ?? 15),
    ageMin: String(f.ageMin ?? 0),
    ageMax: f.ageMax === 99 ? '' : String(f.ageMax ?? ''),
    heightMin: String(f.heightMin ?? 0),
    heightMax: f.heightMax === 999 ? '' : String(f.heightMax ?? ''),
    caMin: String(f.caMin ?? 0),
    caMax: f.caMax === 999 ? '' : String(f.caMax ?? ''),
    paMin: String(f.paMin ?? 0),
    paMax: f.paMax === 999 ? '' : String(f.paMax ?? ''),
    metaMin: String(f.metaMin ?? ''),
    metaMax: String(f.metaMax ?? ''),
    metaPaMin: String(f.metaPaMin ?? ''),
    metaPaMax: String(f.metaPaMax ?? ''),
    foot: String(f.foot ?? ''),
    valueMin: f.valueMin == null ? '' : String(f.valueMin),
    valueMax: f.valueMax == null ? '' : String(f.valueMax),
    feeMin: f.feeMin == null ? '' : String(f.feeMin),
    feeMax: f.feeMax == null ? '' : String(f.feeMax),
    wageMin: f.wageMin == null ? '' : String(f.wageMin),
    wageMax: f.wageMax == null ? '' : String(f.wageMax),
    nat: String(f.nat ?? ''),
    div: String(f.div ?? ''),
    gender: String(f.gender ?? ''),
    transferStatus: String(f.transferStatus || (f.listedOnly ? 'any' : '')),
    contract: f.contract === 'free' || f.freeOnly ? 'free' : '',
    contractExpiry: contractExpiryDraft(f),
    contractTypes: contractTypesDraft(f),
    staffRole: String(f.staffRole ?? ''),
    euOnly: Boolean(f.euOnly),
    ukIrelandOnly: Boolean(f.ukIrelandOnly),
    overseasOnly: Boolean(f.overseasOnly),
    recruitableOnly: f.recruitableOnly !== false,
    shortlistOnly: Boolean(f.shortlistOnly),
    myClubOnly: Boolean(f.myClubOnly),
    freeOnly: false,
    listedOnly: false,
    setForReleaseOnly: Boolean(f.setForReleaseOnly),
    notForSaleOnly: Boolean(f.notForSaleOnly),
    loanStatus: f.loanStatus || ((f as any).onLoanOnly ? 'loan' : ''),
    gameInterest: String(f.gameInterest ?? ''),
    growthMin: f.growthMin == null ? '' : String(f.growthMin),
    growthMax: f.growthMax == null ? '' : String(f.growthMax),
    newOnly: Boolean(f.newOnly),
    advF: attributeDraftsFrom(f.advF),
  };
}

let lastStoreDraft = readDraftFromStore();
let committing = false;
function syncDraftFromStore(): void {
  const next = readDraftFromStore();
  for (const key of Object.keys(next) as Array<keyof typeof next>) {
    const previousValue = lastStoreDraft[key];
    const nextValue = next[key];
    const changed = Array.isArray(nextValue)
      ? !Array.isArray(previousValue) ||
        JSON.stringify(nextValue) !== JSON.stringify(previousValue)
      : nextValue !== previousValue;
    if (!committing && changed) {
      // Keep externally changed fields in sync without discarding unrelated
      // local drafts that have not yet been committed.
      (filters as any)[key] = Array.isArray(nextValue) ? [...nextValue] : nextValue;
    }
  }
  lastStoreDraft = next;
}

activeWatch(watch(
  f,
  syncDraftFromStore,
  { deep: true, flush: 'sync' },
));
activeWatch(watch(
  attributeOptions,
  () => {
    filters.advF = attributeDraftsFrom(filters.advF);
  },
  { flush: 'sync' },
));

const remoteFacets = ref<{
  divisions: { name: string; playerCount: number; reputation: number }[];
  activeDivisions: { name: string; playerCount: number; reputation: number }[];
  staffRoles: string[];
}>({
  divisions: [],
  activeDivisions: [],
  staffRoles: [],
});
const remoteSidebar = computed(() => window.api?.host === 'wails' && !!window.api?.windowFacets);
activeWatch(watch(
  () => [props.mode, state.dataReady, state.dumpStamp] as const,
  async () => {
    if (!remoteSidebar.value || !state.dataReady) return;
    try {
      const result = await window.api.windowFacets!(props.mode);
      if (result && typeof result === 'object') {
        remoteFacets.value = {
          divisions: Array.isArray(result.divisions) ? result.divisions : [],
          activeDivisions: Array.isArray(result.activeDivisions) ? result.activeDivisions : [],
          staffRoles: Array.isArray(result.staffRoles) ? result.staffRoles : [],
        };
      }
    } catch {
      remoteFacets.value = { divisions: [], activeDivisions: [], staffRoles: [] };
    }
  },
  { immediate: true },
));
const historyReady = computed(
  () => !!state.hist && state.hist.dates.length >= 2 &&
    (remoteSidebar.value || state.hist.map.size > 0),
);

const staffRoles = computed<string[]>(() => {
  if (remoteSidebar.value) return [...remoteFacets.value.staffRoles];
  return [...new Set((state.staff as any[]).flatMap((p) => staffRoleKeys(p)))].sort(
    (a, b) => a.localeCompare(b),
  );
});
const interestOptions = computed(() => state.interestTrials.size ? interestLevels : []);
const divisionOptions = computed(() => {
  const counts = new Map<string, number>();
  const reputations = new Map<string, number>();
  if (remoteSidebar.value) {
    for (const row of remoteFacets.value.divisions) {
      const name = String(row.name || '').trim();
      if (!name) continue;
      counts.set(name, (counts.get(name) || 0) + (Number(row.playerCount) || 0));
      reputations.set(name, Math.max(reputations.get(name) || 0, Number(row.reputation) || 0));
    }
  } else {
    for (const row of state.players as any[]) {
      const name = String(row.div || '').trim();
      if (name) counts.set(name, (counts.get(name) || 0) + 1);
    }
    const reputationTotals = new Map<string, number>();
    const reputationCounts = new Map<string, number>();
    for (const club of (state.clubs || []) as any[]) {
      const name = String(club?.div || '').trim();
      if (!name) continue;
      const raw = Number(club?.reputation ?? club?.worldReputation);
      if (Number.isFinite(raw) && raw > 0) {
        reputationTotals.set(name, (reputationTotals.get(name) || 0) + raw);
        reputationCounts.set(name, (reputationCounts.get(name) || 0) + 1);
      }
    }
    for (const [name, total] of reputationTotals) {
      reputations.set(name, total / (reputationCounts.get(name) || 1));
    }
  }
  return [...counts.entries()]
    .map(([name, count]) => ({
      value: name,
      label: name,
      detail: count.toLocaleString(),
      count,
      reputation: reputations.get(name) || 0,
    }))
    .sort((a, b) => b.reputation - a.reputation || b.count - a.count || a.label.localeCompare(b.label));
});
const activeDivisionOptions = computed(() => {
  const active = new Set<string>();
  if (remoteSidebar.value) {
    for (const row of remoteFacets.value.activeDivisions) {
      const name = String(row.name || '').trim();
      if (name) active.add(name);
    }
  } else {
    for (const club of (state.clubs || []) as any[]) {
      if (!['balance', 'transferBudget', 'wageBudget', 'wageUsed', 'corporateFacilities'].some(key => club?.[key] != null)) continue;
      const name = String(club?.div || '').trim();
      if (name) active.add(name);
    }
  }
  return divisionOptions.value.filter(option => active.has(option.value));
});
const nationalityOptions = computed(() => {
  const rows = (staffMode.value ? state.staff : state.players) as any[];
  const counts = new Map<string, number>();
  for (const row of rows) {
    const names = new Set<string>();
    const list = Array.isArray(row?.nat) ? row.nat : [];
    if (list.length && list.every((value: any) => typeof value === 'string')) {
      for (const value of list) if (value.trim()) names.add(value.trim());
    } else {
      for (const value of natsLabel(row).split(',')) {
        const name = value.trim();
        if (name && name !== '–') names.add(name);
      }
    }
    for (const name of names) counts.set(name, (counts.get(name) || 0) + 1);
  }
  return [...counts.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .map(([name, count]) => ({ value: name, label: name, detail: count.toLocaleString() }));
});
const savedFilterOptions = computed(() => [
  { value: '', label: 'Choose a saved filter' },
  ...savedFilters.value.map((preset) => ({ value: preset.name, label: preset.name })),
]);
const metaPositionOptions = computed(() => [
  { value: '', label: 'Highest proficiency' },
  ...META_POSITIONS.map((pos) => ({ value: pos, label: pos })),
]);
const staffRoleOptions = computed(() => [
  { value: '', label: 'All' },
  ...staffRoles.value.map((role) => ({ value: role, label: role })),
]);
const historyOptions = [
  { value: 'last', label: 'Since last dump' },
  { value: 'm6', label: 'Last 6 months' },
  { value: 'y1', label: 'Last year' },
  { value: 'season', label: 'This season' },
  { value: 'all', label: 'Since tracking began' },
];
const genderOptions = [
  { value: '', label: 'All' },
  { value: 'm', label: 'Men' },
  { value: 'v', label: 'Women' },
];
const transferOptions = [
  { value: '', label: 'All' },
  { value: 'sale', label: 'For sale' },
  { value: 'loan', label: 'For loan' },
  { value: 'any', label: 'Either' },
];
const loanStatusOptions = [
  { value: '', label: '-' },
  { value: 'loan', label: 'On loan' },
  { value: 'notLoan', label: 'Not on loan' },
];
const contractOptions = [
  { value: '', label: 'All' },
  { value: 'free', label: 'No contract / Free agent' },
];
const contractExpiryOptions = [
  { value: '', label: 'Any' },
  { value: 'expired', label: 'Expired' },
  { value: 'exp6', label: 'Within 6 months' },
  { value: 'exp12', label: 'Within 12 months' },
];
const interestSelectOptions = computed(() => [
  { value: '', label: interestOptions.value.length ? 'All' : 'Read selected players first' },
  ...interestOptions.value.map((interest) => ({ value: interest, label: interest })),
]);
function num(value: unknown, fallback: number): number {
  const text = String(value ?? '');
  const n = Number(text);
  return text.trim() !== '' && Number.isFinite(n) ? n : fallback;
}

function optionalNum(value: unknown): number | null {
  const text = String(value ?? '').trim();
  if (!text) return null;
  const parsed = Number(text);
  return Number.isFinite(parsed) ? parsed : null;
}

function isAttributeRangeActive(item: AttributeFilterDraft): boolean {
  const min = optionalNum(item.min);
  const max = optionalNum(item.max);
  return (min != null && min > 0) || (max != null && max < 20);
}

function clampInt(value: unknown, fallback: number, min: number, max: number): number {
  const text = String(value ?? '').trim();
  const parsed = text === '' ? fallback : Number.parseInt(text, 10);
  return Math.max(min, Math.min(max, Number.isFinite(parsed) ? parsed : fallback));
}

let commitTimer = 0;
onDeactivated(() => {
  window.clearTimeout(commitTimer);
});
onBeforeUnmount(() => window.clearTimeout(commitTimer));

/** Debounced commit for text/number input. */
function commit(): void {
  window.clearTimeout(commitTimer);
  commitTimer = window.setTimeout(commitNow, 120);
}

/** Write every local field into the store and re-apply filters. */
function commitNow(): void {
  window.clearTimeout(commitTimer);
  committing = true;
  try {
    f.search = filters.search.trim();
    f.nat = filters.nat.trim();
    f.pos = [...filters.pos];
     // An empty live value becomes the lowest valid threshold, while
     // reset/restore explicitly uses 15.
     f.posMinProf = clampInt(filters.posMinProf, 1, 1, 20);
    f.ageMin = num(filters.ageMin, 0);
    f.ageMax = num(filters.ageMax, 99);
    f.heightMin = num(filters.heightMin, 0);
    f.heightMax = num(filters.heightMax, 999);
    f.caMin = num(filters.caMin, 0);
    f.caMax = num(filters.caMax, 999);
    f.paMin = num(filters.paMin, 0);
    f.paMax = num(filters.paMax, 999);
    f.metaMin = optionalNum(filters.metaMin);
    f.metaMax = optionalNum(filters.metaMax);
    f.metaPaMin = optionalNum(filters.metaPaMin);
    f.metaPaMax = optionalNum(filters.metaPaMax);
    f.foot = filters.foot;
    f.valueMin = optionalNum(filters.valueMin);
    f.valueMax = optionalNum(filters.valueMax);
    f.feeMin = optionalNum(filters.feeMin);
    f.feeMax = optionalNum(filters.feeMax);
    f.wageMin = optionalNum(filters.wageMin);
    f.wageMax = optionalNum(filters.wageMax);
    f.div = filters.div.trim();
    f.gender = filters.gender as typeof f.gender;
    f.transferStatus = filters.transferStatus as typeof f.transferStatus;
    f.contract = filters.contract as typeof f.contract;
    f.contractExpiry = filters.contractExpiry;
    f.contractTypes = supportedContractTypes(filters.contractTypes);
    f.staffRole = filters.staffRole;
    f.euOnly = filters.euOnly;
    f.ukIrelandOnly = filters.ukIrelandOnly;
    f.overseasOnly = filters.overseasOnly;
    f.recruitableOnly = filters.recruitableOnly;
    f.shortlistOnly = filters.shortlistOnly;
    f.myClubOnly = filters.myClubOnly;
    // The old boolean controls are now represented by the contract/status
    // dropdowns. Clear their persisted values so they cannot silently stack.
    f.freeOnly = false;
    f.listedOnly = false;
    f.setForReleaseOnly = filters.setForReleaseOnly;
    f.notForSaleOnly = filters.notForSaleOnly;
    f.loanStatus = filters.loanStatus as typeof f.loanStatus;
    f.gameInterest = filters.gameInterest;
    f.growthMin = filters.growthMin.trim() === '' ? null : num(filters.growthMin, 0);
    f.growthMax = filters.growthMax.trim() === '' ? null : num(filters.growthMax, 0);
    f.newOnly = filters.newOnly;
    f.advF = filters.advF
      .filter(isAttributeRangeActive)
      .map((item) => ({
        k: item.k,
        min: optionalNum(item.min),
        max: optionalNum(item.max),
      }));
  } finally {
    committing = false;
  }
  clearRemovedFilters();
  filters.posMinProf = String(f.posMinProf ?? 15);
  applyFilters();
}

function toggleStaffFreeAgent(checked: boolean): void {
  filters.contract = checked ? 'free' : '';
  commitNow();
}

/** Change the position used for meta display and re-apply. */
function onMetaViewChange(value?: string): void {
  state.metaViewPos = normalizeMetaPosition(value || '');
  f.syncMetaFromPosition = false;
  applyFilters();
}

function onHistoryPeriodChange(value?: string): void {
  state.histPeriod = value || 'last';
  void loadHistory().then(applyFilters);
}

/** Position nodes are tri-state-free toggles: click adds, click again removes. */
function togglePos(code: string): void {
  const i = filters.pos.indexOf(code);
  if (i >= 0) filters.pos.splice(i, 1);
  else filters.pos.push(code);
  if (f.syncMetaFromPosition) state.metaViewPos = filters.pos.at(-1) ?? null;
  commitNow();
}

const syncMetaFromPosition = computed({
  get: () => f.syncMetaFromPosition,
  set(enabled: boolean) {
    f.syncMetaFromPosition = enabled;
    state.metaViewPos = enabled ? filters.pos.at(-1) ?? null : null;
    applyFilters();
  },
});

function isSelected(code: string): boolean {
  return filters.pos.includes(code);
}

const active = computed(() => ({
  search: filters.search.trim() !== '',
  metaView: state.metaViewPos != null && state.metaViewPos !== '',
  position: filters.pos.length > 0,
  quality:
    filters.ageMin !== '0' ||
    filters.ageMax !== '' ||
    filters.heightMin !== '0' ||
    filters.heightMax !== '' ||
    filters.caMin !== '0' ||
    filters.caMax !== '' ||
    filters.paMin !== '0' ||
    filters.paMax !== '' ||
    filters.metaMin !== '' ||
    filters.metaMax !== '' ||
    filters.metaPaMin !== '' ||
    filters.metaPaMax !== '' ||
    filters.valueMin !== '' || filters.valueMax !== '' ||
    filters.feeMin !== '' || filters.feeMax !== '' ||
    filters.wageMin !== '' || filters.wageMax !== '' ||
    filters.foot !== '' || filters.advF.some(isAttributeRangeActive),
  origin: filters.nat.trim() !== '' || filters.div.trim() !== '' || nationOptions.some(({key}) => filters[key]),
  staffRole: filters.staffRole !== '' || filters.recruitableOnly,
  availability:
    (filters.myClubOnly && state.mode !== 'myplayer') ||
    filters.shortlistOnly ||
    filters.listedOnly ||
    filters.freeOnly ||
    filters.setForReleaseOnly ||
    filters.notForSaleOnly ||
    filters.loanStatus !== '' ||
    filters.gender !== '' ||
    filters.transferStatus !== '' ||
    filters.contract !== '' ||
    filters.contractExpiry !== '' ||
    filters.contractTypes.length > 0 ||
    filters.gameInterest !== '' || f.interestInTransfer || f.interestInLoan,
  development:
    !staffMode.value &&
    !state.hideCapa &&
    historyReady.value &&
    (filters.growthMin !== '' || filters.growthMax !== '' || filters.newOnly),
}));

function reset(): void {
  window.clearTimeout(commitTimer);
  Object.assign(filters, {
    search: '',
    pos: [],
    posMinProf: '15',
    ageMin: '0',
    ageMax: '',
    heightMin: '0',
    heightMax: '',
    caMin: '0',
    caMax: '',
    paMin: '0',
    paMax: '',
    metaMin: '',
    metaMax: '',
    metaPaMin: '',
    metaPaMax: '',
    foot: '',
    valueMin: '',
    valueMax: '',
    feeMin: '',
    feeMax: '',
    wageMin: '',
    wageMax: '',
    nat: '',
    div: '',
    gender: '',
    transferStatus: '',
    contract: '',
    contractExpiry: '',
    contractTypes: [],
    staffRole: '',
    euOnly: false,
    ukIrelandOnly: false,
    overseasOnly: false,
    recruitableOnly: true,
    shortlistOnly: false,
    myClubOnly: false,
    freeOnly: false,
    listedOnly: false,
    setForReleaseOnly: false,
    notForSaleOnly: false,
    loanStatus: '',
    gameInterest: '',
    growthMin: '',
    growthMax: '',
    newOnly: false,
    advF: attributeDraftsFrom([]),
  });
  state.metaViewPos = null;
  f.syncMetaFromPosition = false;
  Object.assign(f, {
    search: '',
    nat: '',
    div: '',
    gender: '',
    pos: [],
    posMinProf: 15,
    ageMin: 0,
    ageMax: 99,
    heightMin: 0,
    heightMax: 999,
    foot: '',
    caMin: 0,
    caMax: 999,
    paMin: 0,
    paMax: 999,
    metaMin: null,
    metaMax: null,
    metaPaMin: null,
    metaPaMax: null,
    valueMin: null,
    valueMax: null,
    feeMin: null,
    feeMax: null,
    wageMin: null,
    wageMax: null,
    transferStatus: '',
    contract: '',
    contractExpiry: '',
    contractTypes: [],
    staffRole: '',
    euOnly: false,
    ukIrelandOnly: false,
    overseasOnly: false,
    recruitableOnly: true,
    shortlistOnly: false,
    myClubOnly: false,
    freeOnly: false,
    listedOnly: false,
    setForReleaseOnly: false,
    notForSaleOnly: false,
    loanStatus: '',
    gameInterest: '',
    growthMin: null,
    interestInTransfer: false,
    interestInLoan: false,
    growthMax: null,
    newOnly: false,
    advF: [],
  });
  clearRemovedFilters();
  applyFilters();
}

function clearRemovedFilters(): void {
  Object.assign(f, {
    wonderkidOnly: false,
    role: '',
    advStaffF: [],
  });
}

function savePreset(): void {
  const name = window.prompt('Name this filter preset:')?.trim();
  if (!name) return;
  clearRemovedFilters();
  const preset: SavedFilter = {
    name,
    filters: JSON.parse(JSON.stringify(f)),
    metaViewPos: state.metaViewPos,
    histPeriod: state.histPeriod,
  };
  const existing = savedFilters.value.findIndex((item) => item.name.toLowerCase() === name.toLowerCase());
  if (existing >= 0) savedFilters.value.splice(existing, 1, preset);
  else savedFilters.value.push(preset);
  selectedPreset.value = name;
  persistSavedFilters();
}

function loadPreset(): void {
  const preset = savedFilters.value.find((item) => item.name === selectedPreset.value);
  if (!preset) return;
  const presetFilters = { ...preset.filters };
  if (presetFilters.loanStatus !== 'loan' && presetFilters.loanStatus !== 'notLoan') {
    presetFilters.loanStatus = presetFilters.onLoanOnly === true ? 'loan' : '';
  }
  delete presetFilters.onLoanOnly;
  Object.assign(f, {
    heightMin: 0, heightMax: 999, foot: '',
    valueMin: null, valueMax: null, feeMin: null, feeMax: null,
    wageMin: null, wageMax: null, setForReleaseOnly: false, syncMetaFromPosition: false,
    notForSaleOnly: false, loanStatus: '', advF: [],
    interestInTransfer: false, interestInLoan: false,
    ukIrelandOnly: false, overseasOnly: false,
  }, presetFilters, savedMetaBounds(presetFilters));
  if (!f.contract && f.freeOnly) f.contract = 'free';
  if (!f.transferStatus && f.listedOnly) f.transferStatus = 'any';
  f.freeOnly = false;
  f.listedOnly = false;
  clearRemovedFilters();
  state.metaViewPos = normalizeMetaPosition(preset.metaViewPos);
  if (preset.histPeriod) state.histPeriod = preset.histPeriod;
  Object.assign(filters, {
    search: String(f.search ?? ''), pos: Array.isArray(f.pos) ? [...f.pos] : [],
    posMinProf: String(f.posMinProf ?? 15), ageMin: String(f.ageMin ?? 0),
    ageMax: f.ageMax === 99 ? '' : String(f.ageMax ?? ''),
    heightMin: String(f.heightMin ?? 0), heightMax: f.heightMax === 999 ? '' : String(f.heightMax ?? ''),
    caMin: String(f.caMin ?? 0),
    caMax: f.caMax === 999 ? '' : String(f.caMax ?? ''), paMin: String(f.paMin ?? 0),
    paMax: f.paMax === 999 ? '' : String(f.paMax ?? ''), metaMin: String(f.metaMin ?? ''),
    metaMax: String(f.metaMax ?? ''), metaPaMin: String(f.metaPaMin ?? ''),
    metaPaMax: String(f.metaPaMax ?? ''),
    foot: String(f.foot ?? ''),
    valueMin: f.valueMin == null ? '' : String(f.valueMin), valueMax: f.valueMax == null ? '' : String(f.valueMax),
    feeMin: f.feeMin == null ? '' : String(f.feeMin), feeMax: f.feeMax == null ? '' : String(f.feeMax),
    wageMin: f.wageMin == null ? '' : String(f.wageMin), wageMax: f.wageMax == null ? '' : String(f.wageMax),
    nat: String(f.nat ?? ''), div: String(f.div ?? ''),
    gender: String(f.gender ?? ''), transferStatus: String(f.transferStatus ?? ''),
    contract: f.contract === 'free' || f.freeOnly ? 'free' : '',
    contractExpiry: contractExpiryDraft(f),
    contractTypes: contractTypesDraft(f),
    staffRole: String(f.staffRole ?? ''),
    euOnly: Boolean(f.euOnly), recruitableOnly: Boolean(f.recruitableOnly),
    ukIrelandOnly: Boolean(f.ukIrelandOnly), overseasOnly: Boolean(f.overseasOnly),
    shortlistOnly: Boolean(f.shortlistOnly), myClubOnly: Boolean(f.myClubOnly), freeOnly: false,
    listedOnly: false,
    setForReleaseOnly: Boolean(f.setForReleaseOnly), notForSaleOnly: Boolean(f.notForSaleOnly),
    loanStatus: String(f.loanStatus ?? ''),
    gameInterest: String(f.gameInterest ?? ''),
    growthMin: f.growthMin == null ? '' : String(f.growthMin),
    growthMax: f.growthMax == null ? '' : String(f.growthMax), newOnly: Boolean(f.newOnly),
    advF: attributeDraftsFrom(f.advF),
  });
  void loadHistory().then(applyFilters);
}

function closeAdvanced(): void {
  advancedOpen.value = false;
}

function onAdvancedKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') closeAdvanced();
}

watch(advancedOpen, (open) => {
  if (open) document.addEventListener('keydown', onAdvancedKeydown);
  else document.removeEventListener('keydown', onAdvancedKeydown);
});
onBeforeUnmount(() => document.removeEventListener('keydown', onAdvancedKeydown));

function deletePreset(): void {
  if (!selectedPreset.value) return;
  savedFilters.value = savedFilters.value.filter((item) => item.name !== selectedPreset.value);
  selectedPreset.value = '';
  persistSavedFilters();
}

onBeforeUnmount(() => window.clearTimeout(commitTimer));
</script>

<template>
  <aside
    class="flex h-full min-h-0 w-full flex-col gap-3 overflow-y-auto rounded-md border border-slate-700 bg-slate-900 p-3 text-xs"
  >
    <header class="flex flex-col gap-2 border-b border-slate-800 pb-2">
      <div class="min-w-0">
        <h2 class="text-sm font-semibold text-slate-100">
          {{ mode === 'shortlist' ? 'Shortlist filters' : mode === 'staff' ? 'Staff finder' : mode === 'myplayer' ? 'Squad filters' : 'Player search' }}
        </h2>
        <p v-if="mode === 'shortlist' || mode === 'staff'" class="mt-1 leading-relaxed text-slate-500">
          {{ mode === 'shortlist' ? 'Refine the players you have shortlisted.' : 'Find staff by role, experience and availability.' }}
        </p>
      </div>
      <UiButton
        type="button"
        class="w-full justify-center border border-emerald-500/40 px-2 py-1.5 text-emerald-300 hover:bg-emerald-400/10"
        title="Open advanced filters"
        @click="advancedOpen = true"
      >
        <UiIcon name="adjustments-horizontal" class="mr-1" />
        Advanced
      </UiButton>
    </header>

    <section class="flex flex-col gap-1.5">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Saved filters</h3>
      <UiSelect v-model="selectedPreset" :options="savedFilterOptions" class="min-w-0 w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none focus:border-emerald-400" aria-label="Saved filter presets" />
      <div class="flex gap-1.5">
        <UiButton type="button" class="flex-1 rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-white/5" @click="savePreset">Save current</UiButton>
        <UiButton type="button" class="flex-1 rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-white/5 disabled:opacity-40" :disabled="!selectedPreset" @click="loadPreset">Load</UiButton>
        <UiButton type="button" class="rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-white/5 disabled:opacity-40" :disabled="!selectedPreset" title="Delete saved filter" @click="deletePreset"><UiIcon name="trash" /></UiButton>
      </div>
    </section>

    <section class="flex flex-col gap-1.5">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Search</h3>
      <UiInput
        v-model="filters.search"
        class="min-w-0 w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400"
        placeholder="Search name or club"
        @input="commit()"
      />
    </section>

    <section class="flex flex-col gap-2">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Nationality &amp; competition</h3>
      <label class="flex flex-col gap-1 text-slate-400">
        Nationality
        <AutocompleteInput
          v-model="filters.nat"
          :options="nationalityOptions"
          placeholder="e.g. Netherlands"
          aria-label="Nationality"
          @input="commit()"
          @select="commitNow"
        />
      </label>
      <label class="flex flex-col gap-1 text-slate-400">
        Division / competition
        <AutocompleteInput
          v-model="filters.div"
          :options="divisionOptions"
          :initial-options="activeDivisionOptions"
          open-on-empty
          empty-label="Active leagues"
          placeholder="e.g. Premier League"
          input-id="division-filter"
          aria-label="Division or competition"
          @input="commit()"
          @select="commitNow"
        />
      </label>
      <label v-for="item in nationOptions" :key="item.key" :title="item.title" class="flex cursor-pointer items-center gap-2 text-slate-300">
        <UiCheckbox v-model="filters[item.key]" :aria-label="item.label" @update:model-value="commitNow()" />
        {{ item.label }}
      </label>
    </section>

    <section v-if="!staffMode" class="flex flex-col gap-1.5">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Meta for position</h3>
      <UiSelect
        :model-value="state.metaViewPos ?? ''"
        :options="metaPositionOptions"
        class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400"
        aria-label="Meta position"
        @update:model-value="onMetaViewChange"
      />
    </section>

    <section v-if="!staffMode" class="flex flex-col gap-1.5">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Position</h3>
      <svg viewBox="0 0 100 104" xmlns="http://www.w3.org/2000/svg" class="mx-auto block h-auto w-full max-w-[190px]">
        <rect x="1" y="1" width="98" height="102" rx="3" class="fill-emerald-950 stroke-slate-700" />
        <line x1="1" y1="52" x2="99" y2="52" class="stroke-emerald-900" />
        <circle cx="50" cy="52" r="10" class="fill-none stroke-emerald-900" />
        <rect x="30" y="1" width="40" height="14" class="fill-none stroke-emerald-900" />
        <rect x="30" y="89" width="40" height="14" class="fill-none stroke-emerald-900" />
        <g
          v-for="p in POSITIONS"
          :key="p.code"
          class="cursor-pointer select-none"
          :transform="`translate(${p.x},${p.y})`"
          @click="togglePos(p.code)"
        >
          <circle
            r="7.5"
            stroke-width="0.8"
            class="fill-emerald-950 stroke-emerald-900 transition-colors hover:stroke-emerald-300"
            :style="isSelected(p.code) ? { fill: '#047857', stroke: '#6ee7b7', strokeWidth: 1.5 } : undefined"
          />
          <text
            text-anchor="middle"
            dominant-baseline="central"
            font-size="5"
            class="pointer-events-none fill-slate-300 font-bold"
            :style="isSelected(p.code) ? { fill: '#ecfdf5' } : undefined"
          >
            {{ p.code }}
          </text>
        </g>
      </svg>
      <label v-if="!staffMode" class="flex cursor-pointer items-center gap-2 self-center text-xs text-slate-400">
        <UiCheckbox v-model="syncMetaFromPosition" aria-label="Set selected position as meta reference" />
        Use selected position for Meta
      </label>
    </section>

    <label v-if="!staffMode" class="flex items-center justify-between gap-2 text-slate-400">
      Min. position proficiency
      <UiInput v-model="filters.posMinProf" type="number" min="1" max="20" step="1" class="w-16 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" @input="commit()" @change="commitNow()" />
    </label>

    <section class="flex flex-col gap-1.5">
      <template v-for="range in sidebarRanges" :key="range.min">
        <h3 v-if="range.visible" class="text-xs font-bold uppercase tracking-wider text-slate-500">{{ range.label }}</h3>
        <div v-if="range.visible" class="flex items-center gap-1 text-slate-400">
          <UiInput v-model="filters[range.min]" :aria-label="`${range.label} minimum`" class="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400" :inputmode="range.min === 'ageMin' ? 'numeric' : 'decimal'" placeholder="Min" @input="commit()" />
          <span class="text-slate-600">to</span>
          <UiInput v-model="filters[range.max]" :aria-label="`${range.label} maximum`" class="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400" :inputmode="range.min === 'ageMin' ? 'numeric' : 'decimal'" placeholder="Max" @input="commit()" />
        </div>
      </template>
      <label v-if="!staffMode && state.genderPreference === 'both'" class="flex flex-col gap-1 text-slate-400">
        Gender
        <UiSelect v-model="filters.gender" :options="genderOptions" class="w-full" aria-label="Gender" @update:model-value="commitNow" />
      </label>
    </section>

    <section v-if="!staffMode" class="flex flex-col gap-2">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Availability</h3>
      <label class="flex flex-col gap-1 text-slate-400">
        Transfer status
        <UiSelect v-model="filters.transferStatus" :options="transferOptions" class="w-full" aria-label="Transfer status" @update:model-value="commitNow" />
      </label>
      <label class="flex flex-col gap-1 text-slate-400">
        Contract
        <UiSelect v-model="filters.contract" :options="contractOptions" class="w-full" aria-label="Contract" @update:model-value="commitNow" />
      </label>
      <label class="flex flex-col gap-1 text-slate-400">
        Contract expiry
        <UiSelect v-model="filters.contractExpiry" :options="contractExpiryOptions" class="w-full" aria-label="Contract expiry" @update:model-value="commitNow" />
      </label>
      <ContractTypeFilter v-model="filters.contractTypes" @update:model-value="commitNow" />
      <label class="flex flex-col gap-1 text-slate-400">
        Loan status
        <UiSelect v-model="filters.loanStatus" :options="loanStatusOptions" class="w-full" aria-label="Loan status" @update:model-value="commitNow" />
      </label>
    </section>

    <section v-if="mode === 'players' || mode === 'shortlist'" class="mt-auto flex flex-col gap-2">
      <label class="flex cursor-pointer items-center gap-2 text-slate-300">
        <UiCheckbox v-model="f.interestInTransfer" :disabled="!state.interestTrials.size && !f.interestInTransfer" aria-label="Interest in Transfer" @update:model-value="applyFilters()" />
        Interest in Transfer
      </label>
      <label class="flex cursor-pointer items-center gap-2 text-slate-300">
        <UiCheckbox v-model="f.interestInLoan" :disabled="!state.interestTrials.size && !f.interestInLoan" aria-label="Interest in Loan" @update:model-value="applyFilters()" />
        Interest in Loan
      </label>
    </section>
    <UiButton
      class="rounded border border-slate-700 px-2 py-1.5 text-slate-300 hover:bg-white/5"
      :class="{ 'mt-auto': staffMode || mode === 'myplayer' }"
      @click="reset"
    >
      Clear filters
    </UiButton>
  </aside>

  <Teleport to="body">
    <div v-if="advancedOpen" class="fixed inset-0 z-[100] flex items-center justify-center bg-black/70 p-4" @click.self="closeAdvanced" @keydown.esc.stop="closeAdvanced">
      <section role="dialog" aria-modal="true" aria-labelledby="advanced-filter-title" tabindex="-1" class="flex max-h-[92vh] w-full max-w-5xl flex-col overflow-hidden rounded-xl border border-slate-700 bg-slate-900 shadow-2xl">
        <header class="flex items-start justify-between gap-4 border-b border-slate-700 p-4">
          <div>
            <h2 id="advanced-filter-title" class="text-base font-semibold text-slate-100">Advanced filters</h2>
            <p class="mt-1 text-xs text-slate-400">Combine detailed scouting, ability, contract and availability criteria.</p>
          </div>
          <UiButton type="button" class="h-8 w-8 p-0 text-slate-400 hover:text-white" title="Close advanced filters" @click="closeAdvanced"><UiIcon name="x" /></UiButton>
        </header>

        <div class="min-h-0 flex-1 overflow-y-auto p-4">
          <div class="grid gap-4 lg:grid-cols-2">
            <section class="space-y-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3">
              <h3 class="font-semibold text-slate-200">Saved filters &amp; search</h3>
              <UiSelect v-model="selectedPreset" :options="savedFilterOptions" class="w-full" aria-label="Saved filter presets" />
              <div class="flex gap-2">
                <UiButton type="button" class="flex-1 border border-slate-700 px-2 py-1.5 text-slate-300 hover:bg-white/5" @click="savePreset">Save current</UiButton>
                <UiButton type="button" class="flex-1 border border-slate-700 px-2 py-1.5 text-slate-300 hover:bg-white/5 disabled:opacity-40" :disabled="!selectedPreset" @click="loadPreset">Load</UiButton>
                <UiButton type="button" class="border border-slate-700 px-2 py-1.5 text-slate-300 hover:bg-white/5 disabled:opacity-40" :disabled="!selectedPreset" title="Delete saved filter" @click="deletePreset"><UiIcon name="trash" /></UiButton>
              </div>
              <label class="flex flex-col gap-1 text-slate-400">
                Search name or club
                <UiInput v-model="filters.search" class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" placeholder="Search name or club" @input="commit()" />
              </label>
            </section>

            <section class="space-y-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3">
              <h3 class="font-semibold text-slate-200">Nationality &amp; competition</h3>
              <label class="flex flex-col gap-1 text-slate-400">
                Nationality
                <AutocompleteInput
                  v-model="filters.nat"
                  :options="nationalityOptions"
                  placeholder="e.g. Netherlands"
                  aria-label="Nationality"
                  @input="commit()"
                  @select="commitNow"
                />
              </label>
              <label class="flex flex-col gap-1 text-slate-400">
                Division / competition
                <AutocompleteInput
                  v-model="filters.div"
                  :options="divisionOptions"
                  open-on-empty
                  empty-label="All divisions"
                  placeholder="e.g. Premier League"
                  aria-label="Division or competition"
                  @input="commit()"
                  @select="commitNow"
                />
              </label>
              <label v-for="item in nationOptions" :key="item.key" :title="item.title" class="flex cursor-pointer items-center gap-2 text-slate-300">
                <UiCheckbox v-model="filters[item.key]" :aria-label="item.label" @update:model-value="commitNow()" />
                {{ item.label }}
              </label>
            </section>

            <section v-if="!staffMode" class="space-y-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3 lg:col-span-2">
              <h3 class="font-semibold text-slate-200">Squad selection</h3>
              <div class="grid gap-3 sm:grid-cols-2">
                <label class="flex flex-col gap-1 text-slate-400">
                  Meta for position
                  <UiSelect
                    :model-value="state.metaViewPos ?? ''"
                    :options="metaPositionOptions"
                    class="w-full"
                    aria-label="Meta position"
                    @update:model-value="onMetaViewChange"
                  />
                </label>
                <label class="flex flex-col gap-1 text-slate-400">
                  Minimum position proficiency
                  <UiInput v-model="filters.posMinProf" type="number" min="1" max="20" step="1" class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" @input="commit()" @change="commitNow()" />
                </label>
              </div>
              <div class="grid grid-cols-2 gap-3">
                <label class="flex flex-col gap-1 text-slate-400">
                  Minimum age
                  <UiInput v-model="filters.ageMin" inputmode="numeric" placeholder="0" class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" @input="commit()" />
                </label>
                <label class="flex flex-col gap-1 text-slate-400">
                  Maximum age
                  <UiInput v-model="filters.ageMax" inputmode="numeric" placeholder="Any" class="w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" @input="commit()" />
                </label>
              </div>
              <label class="flex flex-col gap-1 text-slate-400">
                Gender
                <UiSelect v-model="filters.gender" :options="genderOptions" aria-label="Gender filter" @update:model-value="commitNow" />
              </label>
              <div class="flex flex-wrap gap-1.5" role="group" aria-label="Position filters">
                <UiButton
                  v-for="position in POSITIONS"
                  :key="position.code"
                  type="button"
                  class="min-w-11 border px-2 py-1 text-xs"
                  :class="isSelected(position.code) ? 'border-emerald-400 bg-emerald-400/15 text-emerald-200' : 'border-slate-700 text-slate-300 hover:border-slate-500'"
                  :aria-pressed="isSelected(position.code)"
                  @click="togglePos(position.code)"
                >
                  {{ position.code }}
                </UiButton>
              </div>
              <label class="flex cursor-pointer items-center gap-2 text-slate-300">
                <UiCheckbox v-model="syncMetaFromPosition" aria-label="Use selected position for Meta" />
                Use selected position for Meta
              </label>
            </section>

            <section class="space-y-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3">
              <h3 class="font-semibold text-slate-200">Ability &amp; physical profile</h3>
              <div class="grid grid-cols-2 gap-3">
                <label v-for="range in [
                  { label: 'Current ability (CA)', min: 'caMin', max: 'caMax' },
                  { label: 'Potential ability (PA)', min: 'paMin', max: 'paMax' },
                  { label: 'Meta score', min: 'metaMin', max: 'metaMax' },
                  { label: 'Meta potential', min: 'metaPaMin', max: 'metaPaMax' },
                  { label: 'Height (cm)', min: 'heightMin', max: 'heightMax' },
                ]" :key="range.min" class="flex flex-col gap-1 text-slate-400">
                  {{ range.label }}
                  <span class="flex items-center gap-1">
                    <UiInput v-model="(filters as any)[range.min]" class="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" inputmode="numeric" placeholder="Min" @input="commit()" />
                    <span class="text-slate-600">–</span>
                    <UiInput v-model="(filters as any)[range.max]" class="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" inputmode="numeric" placeholder="Max" @input="commit()" />
                  </span>
                </label>
                <label class="flex flex-col gap-1 text-slate-400">
                  Preferred foot
                  <UiSelect v-model="filters.foot" :options="[{value:'',label:'Any'}, {value:'left',label:'Left or both'}, {value:'right',label:'Right or both'}, {value:'both',label:'Both feet'}]" aria-label="Preferred foot" @update:model-value="commitNow" />
                </label>
              </div>
              <p v-if="!staffMode" class="text-[11px] text-slate-500">CA, PA and meta filters are position-independent except when a meta position is selected.</p>
            </section>

            <section v-if="!staffMode" class="space-y-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3">
              <h3 class="font-semibold text-slate-200">Value &amp; contract</h3>
              <ContractTypeFilter v-model="filters.contractTypes" @update:model-value="commitNow" />
              <div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
                <label v-for="range in [
                  { label: 'Estimated value', min: 'valueMin', max: 'valueMax' },
                  { label: 'Asking price', min: 'feeMin', max: 'feeMax' },
                  { label: 'Wage', min: 'wageMin', max: 'wageMax' },
                ]" :key="range.min" class="flex flex-col gap-1 text-slate-400">
                  {{ range.label }}
                  <span class="flex items-center gap-1">
                    <UiInput v-model="(filters as any)[range.min]" class="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" inputmode="numeric" placeholder="Min" @input="commit()" />
                    <UiInput v-model="(filters as any)[range.max]" class="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" inputmode="numeric" placeholder="Max" @input="commit()" />
                  </span>
                </label>
              </div>
              <div class="grid gap-3 sm:grid-cols-2">
                <label class="flex flex-col gap-1 text-slate-400">Transfer status
                  <UiSelect v-model="filters.transferStatus" :options="transferOptions" aria-label="Transfer status" @update:model-value="commitNow" />
                </label>
                <label class="flex flex-col gap-1 text-slate-400">Contract
                  <UiSelect v-model="filters.contract" :options="contractOptions" aria-label="Contract" @update:model-value="commitNow" />
                </label>
                <label class="flex flex-col gap-1 text-slate-400">Contract expiry
                  <UiSelect v-model="filters.contractExpiry" :options="contractExpiryOptions" aria-label="Contract expiry" @update:model-value="commitNow" />
                </label>
              </div>
            </section>

            <section class="space-y-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3">
              <h3 class="font-semibold text-slate-200">Availability &amp; status</h3>
              <div class="grid gap-2 sm:grid-cols-2">
                <label v-if="!staffMode && mode !== 'myplayer'" class="flex cursor-pointer items-center gap-2 text-slate-300"><UiCheckbox v-model="filters.myClubOnly" aria-label="My club only" @change="commitNow()" />My club only</label>
                <label v-if="!staffMode && mode !== 'shortlist'" class="flex cursor-pointer items-center gap-2 text-slate-300"><UiCheckbox v-model="filters.shortlistOnly" aria-label="Shortlist only" @change="commitNow()" />Shortlist only</label>
                <label v-if="!staffMode" class="flex cursor-pointer items-center gap-2 text-slate-300"><UiCheckbox v-model="filters.setForReleaseOnly" aria-label="Set for release" @change="commitNow()" />Set for release</label>
                <label v-if="!staffMode" class="flex cursor-pointer items-center gap-2 text-slate-300"><UiCheckbox v-model="filters.notForSaleOnly" aria-label="Not for sale" @change="commitNow()" />Not for sale</label>
                <label v-if="!staffMode" class="flex flex-col gap-1 text-slate-400">
                  Loan status
                  <UiSelect v-model="filters.loanStatus" :options="loanStatusOptions" aria-label="Loan status" @update:model-value="commitNow" />
                </label>
                <label v-if="staffMode" class="flex cursor-pointer items-center gap-2 text-slate-300"><UiCheckbox v-model="filters.recruitableOnly" aria-label="Recruitable staff only" @change="commitNow()" />Recruitable only</label>
                <label v-if="staffMode" class="flex cursor-pointer items-center gap-2 text-slate-300">
                  <UiCheckbox :model-value="filters.contract === 'free'" aria-label="Free agent staff"
                    @update:model-value="toggleStaffFreeAgent($event === true)" />
                  Free agent
                </label>
              </div>
              <div v-if="staffMode" class="grid gap-3 sm:grid-cols-2">
                <label class="flex flex-col gap-1 text-slate-400">Staff role
                  <UiSelect v-model="filters.staffRole" :options="staffRoleOptions" aria-label="Staff role" @update:model-value="commitNow" />
                </label>
              </div>
              <div v-if="!staffMode && interestOptions.length" class="grid gap-3 sm:grid-cols-2">
                <label class="flex flex-col gap-1 text-slate-400">Game interest
                  <UiSelect v-model="filters.gameInterest" :options="interestSelectOptions" aria-label="Game interest" @update:model-value="commitNow" />
                </label>
                <label class="flex flex-col gap-1 text-slate-400">Interest type
                  <UiSelect v-model="state.interestKind" :options="[{value:'transfer',label:'Transfer'}, {value:'loan',label:'Loan'}]" aria-label="Interest type" />
                </label>
              </div>
            </section>

            <section v-if="!staffMode" class="space-y-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3">
              <h3 class="font-semibold text-slate-200">Development history</h3>
              <label v-if="historyReady" class="flex flex-col gap-1 text-slate-400">History period
                <UiSelect :model-value="state.histPeriod" :options="historyOptions" aria-label="History period" @update:model-value="onHistoryPeriodChange" />
              </label>
              <label class="flex flex-col gap-1 text-slate-400">CA growth
                <span class="flex items-center gap-2">
                  <UiInput v-model="filters.growthMin" class="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" placeholder="Min" @input="commit()" />
                  <UiInput v-model="filters.growthMax" class="min-w-0 flex-1 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none focus:border-emerald-400" placeholder="Max" @input="commit()" />
                </span>
              </label>
              <label class="flex cursor-pointer items-center gap-2 text-slate-300"><UiCheckbox v-model="filters.newOnly" aria-label="Only new players" @change="commitNow()" />Only new players</label>
            </section>

            <section v-if="!staffMode" class="space-y-3 rounded-lg border border-slate-800 bg-slate-950/40 p-3 lg:col-span-2">
              <h3 class="font-semibold text-slate-200">Player attributes</h3>
              <p class="text-xs text-slate-500">Choose a range for each attribute. Default values (0–20) do not narrow the results.</p>
              <div v-if="attributeGroups.length" class="space-y-4">
                <section v-for="group in attributeGroups" :key="group.label" class="space-y-2">
                  <h4 class="border-b border-slate-800 pb-1 text-xs font-semibold uppercase tracking-wide text-emerald-300">{{ group.label }}</h4>
                  <div class="grid gap-x-4 gap-y-1 sm:grid-cols-2 xl:grid-cols-3">
                    <label
                      v-for="key in group.keys"
                      :key="`${group.label}-${key}`"
                      class="grid grid-cols-[minmax(0,1fr)_3.5rem_auto_3.5rem] items-center gap-1.5 rounded px-1 py-1 text-xs text-slate-300 hover:bg-white/5"
                    >
                      <span class="truncate" :title="attributeLabel(key)">{{ attributeLabel(key) }}</span>
                      <UiInput v-model="attributeDraft(key).min" type="number" min="0" max="20" step="1" :aria-label="`${attributeLabel(key)} minimum`" class="w-full rounded border border-slate-700 bg-slate-950 px-1.5 py-1 text-right text-slate-200 outline-none focus:border-emerald-400" @input="commit()" />
                      <span class="text-slate-600">–</span>
                      <UiInput v-model="attributeDraft(key).max" type="number" min="0" max="20" step="1" :aria-label="`${attributeLabel(key)} maximum`" class="w-full rounded border border-slate-700 bg-slate-950 px-1.5 py-1 text-right text-slate-200 outline-none focus:border-emerald-400" @input="commit()" />
                    </label>
                  </div>
                </section>
              </div>
              <p v-else class="text-xs text-slate-500">No player attributes are available.</p>
            </section>
          </div>
        </div>
        <footer class="flex items-center justify-between border-t border-slate-700 p-3">
          <span class="text-xs text-slate-500">Filters update results automatically.</span>
          <div class="flex gap-2">
            <UiButton type="button" class="border border-slate-700 px-3 py-1.5 text-slate-300 hover:bg-white/5" @click="reset">Reset all</UiButton>
            <UiButton type="button" class="bg-emerald-500/15 px-3 py-1.5 text-emerald-200 hover:bg-emerald-500/25" @click="closeAdvanced">Done</UiButton>
          </div>
        </footer>
      </section>
    </div>
  </Teleport>
</template>

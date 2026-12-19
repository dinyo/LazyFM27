<script setup lang="ts">
import UiInput from './ui/UiInput.vue';
import { interestLevels, trialLabel } from '../lib/interest';
import UiCheckbox from './ui/UiCheckbox.vue';
import UiSelect from './ui/UiSelect.vue';
import UiButton from './ui/UiButton.vue';
import UiIcon from './ui/UiIcon.vue';
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue';
import { state, applyFilters, loadHistory } from '../stores/state';
import {
  META_POSITIONS,
  normalizeMetaPosition,
  POS_TO_META_GROUP,
  staffRoleKeys,
} from '../lib/models';

// Pitch node layout, copied from superscout24 (viewBox 0 0 100 104).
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

const props = defineProps<{ mode: 'players' | 'myplayer' | 'shortlist' | 'staff'; selectedIds?: Set<number> }>();
const checking = ref(false);
const reports = ref<string[]>([]);
const progress = ref('');
watch(() => state.interestKind, () => {
  reports.value = [];
  applyFilters();
});
let generation = 0;
function stopChecks() {
  generation++;
  progress.value = checking.value ? 'Stopping after current batch…' : '';
}
onBeforeUnmount(stopChecks);
watch(() => state.allPlayers, () => {
  stopChecks();
  reports.value = [];
});
async function checkSelected() {
  if (checking.value || !props.selectedIds?.size) return;
  const ids = [...props.selectedIds];
  const names = new Map(state.players.filter(p => props.selectedIds?.has(p.id)).map(p => [p.id, p.name]));
  const version = ++generation;
  checking.value = true;
  reports.value = [];
  try {
    for (let index = 0; index < ids.length; index += 4) {
      const batch = ids.slice(index, index + 4);
      progress.value = `Checking ${index + batch.length}/${ids.length}…`;
      try {
        const rows = await window.api.checkInterest(batch, state.meta.myClub);
        if (version !== generation) break;
        for (const id of batch) {
          state.interestTrials.set(id, rows[id]);
          const value = rows[id][state.interestKind];
          reports.value.push(`${names.get(id) || id} · ${value.startsWith('Unavailable:') ? value : trialLabel(value)}`);
        }
      } catch (error) {
        if (version !== generation) break;
        if (batch.length !== 1) throw error;
        const id = batch[0];
        const message = String(error);
        const ownPlayer = message.includes('Player already at this club');
        if (!ownPlayer && !/Expected one player and one linked manager, found \d+ and 1\./.test(message)) throw error;
        const status = ownPlayer ? 'Already at club' : 'Unavailable: player not uniquely identified in this save';
        state.interestTrials.set(id, { transfer: status, loan: status });
        reports.value.push(`${names.get(id) || id} · ${status}`);
      }
    }
  } catch (error) {
    if (version === generation) reports.value.push(String(error).replace(/^.*?Error: /g, ''));
  } finally {
    checking.value = false;
    progress.value = '';
    if (state.filters.gameInterest) applyFilters();
  }
}
const f = state.filters;
type SavedFilter = { name: string; filters: Record<string, unknown>; metaViewPos: string | null; histPeriod?: string };
const savedFilters = ref<SavedFilter[]>([]);
const selectedPreset = ref('');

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
  caMin: String(f.caMin ?? 0),
  caMax: f.caMax === 999 ? '' : String(f.caMax ?? ''),
  paMin: String(f.paMin ?? 0),
  paMax: f.paMax === 999 ? '' : String(f.paMax ?? ''),
  metaMin: String(f.metaMin ?? 0),
  metaMax: f.metaMax === 99 ? '' : String(f.metaMax ?? ''),
  metaPaMin: String(f.metaPaMin ?? 0),
  metaPaMax: f.metaPaMax === 99 ? '' : String(f.metaPaMax ?? ''),
  nat: String(f.nat ?? ''),
  div: String(f.div ?? ''),
  gender: String(f.gender ?? ''),
  transferStatus: String(f.transferStatus ?? ''),
  contract: String(f.contract ?? ''),
  staffRole: String(f.staffRole ?? ''),
  euOnly: Boolean(f.euOnly),
  recruitableOnly: f.recruitableOnly !== false,
  shortlistOnly: Boolean(f.shortlistOnly),
  myClubOnly: Boolean(f.myClubOnly),
  freeOnly: Boolean(f.freeOnly),
  listedOnly: Boolean(f.listedOnly),
  gameInterest: String(f.gameInterest ?? ''),
  growthMin: f.growthMin == null ? '' : String(f.growthMin),
  growthMax: f.growthMax == null ? '' : String(f.growthMax),
  newOnly: Boolean(f.newOnly),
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
    caMin: String(f.caMin ?? 0),
    caMax: f.caMax === 999 ? '' : String(f.caMax ?? ''),
    paMin: String(f.paMin ?? 0),
    paMax: f.paMax === 999 ? '' : String(f.paMax ?? ''),
    metaMin: String(f.metaMin ?? 0),
    metaMax: f.metaMax === 99 ? '' : String(f.metaMax ?? ''),
    metaPaMin: String(f.metaPaMin ?? 0),
    metaPaMax: f.metaPaMax === 99 ? '' : String(f.metaPaMax ?? ''),
    nat: String(f.nat ?? ''),
    div: String(f.div ?? ''),
    gender: String(f.gender ?? ''),
    transferStatus: String(f.transferStatus ?? ''),
    contract: String(f.contract ?? ''),
    staffRole: String(f.staffRole ?? ''),
    euOnly: Boolean(f.euOnly),
    recruitableOnly: f.recruitableOnly !== false,
    shortlistOnly: Boolean(f.shortlistOnly),
    myClubOnly: Boolean(f.myClubOnly),
    freeOnly: Boolean(f.freeOnly),
    listedOnly: Boolean(f.listedOnly),
    gameInterest: String(f.gameInterest ?? ''),
    growthMin: f.growthMin == null ? '' : String(f.growthMin),
    growthMax: f.growthMax == null ? '' : String(f.growthMax),
    newOnly: Boolean(f.newOnly),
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
        nextValue.length !== previousValue.length ||
        nextValue.some((value, index) => value !== previousValue[index])
      : nextValue !== previousValue;
    if (!committing && changed) {
      // Keep externally changed fields in sync without discarding unrelated
      // local drafts that have not yet been committed.
      (filters as any)[key] = Array.isArray(nextValue) ? [...nextValue] : nextValue;
    }
  }
  lastStoreDraft = next;
}

watch(
  f,
  syncDraftFromStore,
  { deep: true, flush: 'sync' },
);

const staffMode = computed(() => props.mode === 'staff');
const historyReady = computed(
  () => !!state.hist && state.hist.dates.length >= 2 && state.hist.map.size > 0,
);

const staffRoles = computed<string[]>(() =>
  [...new Set((state.staff as any[]).flatMap((p) => staffRoleKeys(p)))].sort(
    (a, b) => a.localeCompare(b),
  ),
);
const interestOptions = computed(() => state.interestTrials.size ? interestLevels : []);
interface DivisionOption {
  name: string;
  playerCount: number;
}

const divisionOptions = computed<DivisionOption[]>(() => {
  const rows = (staffMode.value ? state.staff : state.players) as any[];
  const counts = new Map<string, number>();
  for (const row of rows) {
    const name = String(row.div || '').trim();
    if (name) counts.set(name, (counts.get(name) || 0) + 1);
  }
  return [...counts.entries()].map(([name, playerCount]) => ({ name, playerCount }));
});
const filteredDivisionOptions = computed<DivisionOption[]>(() => {
  const query = filters.div.trim().toLocaleLowerCase();
  const matches = divisionOptions.value
    .filter((division) => !query || division.name.toLocaleLowerCase().includes(query))
    .sort((a, b) => query
      ? a.name.localeCompare(b.name)
      : b.playerCount - a.playerCount || a.name.localeCompare(b.name));
  return matches.slice(0, query ? 50 : 12);
});
const divisionSuggestionsOpen = ref(false);
const highlightedDivision = ref(-1);

function openDivisionSuggestions(): void {
  divisionSuggestionsOpen.value = true;
  highlightedDivision.value = -1;
}

function closeDivisionSuggestions(): void {
  window.setTimeout(() => {
    divisionSuggestionsOpen.value = false;
    highlightedDivision.value = -1;
  }, 120);
}

function selectDivision(division: string): void {
  filters.div = division;
  divisionSuggestionsOpen.value = false;
  highlightedDivision.value = -1;
  commitNow();
}

function onDivisionKeydown(event: KeyboardEvent): void {
  const options = filteredDivisionOptions.value;
  if (event.key === 'ArrowDown') {
    event.preventDefault();
    divisionSuggestionsOpen.value = true;
    highlightedDivision.value = options.length
      ? (highlightedDivision.value + 1) % options.length
      : -1;
  } else if (event.key === 'ArrowUp') {
    event.preventDefault();
    divisionSuggestionsOpen.value = true;
    highlightedDivision.value = options.length
      ? (highlightedDivision.value - 1 + options.length) % options.length
      : -1;
  } else if (event.key === 'Enter' && divisionSuggestionsOpen.value && highlightedDivision.value >= 0) {
    event.preventDefault();
    const option = options[highlightedDivision.value];
    if (option) selectDivision(option.name);
  } else if (event.key === 'Escape') {
    divisionSuggestionsOpen.value = false;
    highlightedDivision.value = -1;
  }
}
const savedFilterOptions = computed(() => [
  { value: '', label: 'Choose a saved filter' },
  ...savedFilters.value.map((preset) => ({ value: preset.name, label: preset.name })),
]);
const metaPositionOptions = computed(() => [
  { value: '', label: 'Best' },
  ...META_POSITIONS.map((pos) => ({ value: pos, label: `${pos} — ${POS_TO_META_GROUP[pos]}` })),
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
const contractOptions = [
  { value: '', label: 'All' },
  { value: 'free', label: 'Free agent' },
  { value: 'exp6', label: '< 6 mo' },
  { value: 'exp12', label: '< 1 yr' },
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

function clampInt(value: unknown, fallback: number, min: number, max: number): number {
  const text = String(value ?? '').trim();
  const parsed = text === '' ? fallback : Number.parseInt(text, 10);
  return Math.max(min, Math.min(max, Number.isFinite(parsed) ? parsed : fallback));
}

let commitTimer = 0;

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
     // Match superscout24's live input handler: an empty value becomes the
     // lowest valid threshold, while reset/restore explicitly uses 15.
     f.posMinProf = clampInt(filters.posMinProf, 1, 1, 20);
    f.ageMin = num(filters.ageMin, 0);
    f.ageMax = num(filters.ageMax, 99);
    f.caMin = num(filters.caMin, 0);
    f.caMax = num(filters.caMax, 999);
    f.paMin = num(filters.paMin, 0);
    f.paMax = num(filters.paMax, 999);
    f.metaMin = num(filters.metaMin, 0);
    f.metaMax = num(filters.metaMax, 99);
    f.metaPaMin = num(filters.metaPaMin, 0);
    f.metaPaMax = num(filters.metaPaMax, 99);
    f.div = filters.div.trim();
    f.gender = filters.gender as typeof f.gender;
    f.transferStatus = filters.transferStatus as typeof f.transferStatus;
    f.contract = filters.contract as typeof f.contract;
    f.staffRole = filters.staffRole;
    f.euOnly = filters.euOnly;
    f.recruitableOnly = filters.recruitableOnly;
    f.shortlistOnly = filters.shortlistOnly;
    f.myClubOnly = filters.myClubOnly;
    f.freeOnly = filters.freeOnly;
    f.listedOnly = filters.listedOnly;
    f.gameInterest = filters.gameInterest;
    f.growthMin = filters.growthMin.trim() === '' ? null : num(filters.growthMin, 0);
    f.growthMax = filters.growthMax.trim() === '' ? null : num(filters.growthMax, 0);
    f.newOnly = filters.newOnly;
  } finally {
    committing = false;
  }
  clearRemovedFilters();
  filters.posMinProf = String(f.posMinProf ?? 15);
  applyFilters();
}

/** Change the position used for meta display and re-apply. */
function onMetaViewChange(value?: string): void {
  state.metaViewPos = normalizeMetaPosition(value || '');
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
  commitNow();
}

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
    filters.caMin !== '0' ||
    filters.caMax !== '' ||
    filters.paMin !== '0' ||
    filters.paMax !== '' ||
    (!staffMode.value &&
      (filters.metaMin !== '0' ||
        filters.metaMax !== '' ||
        filters.metaPaMin !== '0' ||
        filters.metaPaMax !== '')),
  origin: filters.nat.trim() !== '' || filters.div.trim() !== '' || filters.euOnly,
  staffRole: filters.staffRole !== '' || filters.recruitableOnly,
  availability:
    (filters.myClubOnly && state.mode !== 'myplayer') ||
    filters.shortlistOnly ||
    filters.listedOnly ||
    filters.freeOnly ||
    filters.gender !== '' ||
    filters.transferStatus !== '' ||
    filters.contract !== '' ||
    filters.gameInterest !== '',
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
    caMin: '0',
    caMax: '',
    paMin: '0',
    paMax: '',
    metaMin: '0',
    metaMax: '',
    metaPaMin: '0',
    metaPaMax: '',
    nat: '',
    div: '',
    gender: '',
    transferStatus: '',
    contract: '',
    staffRole: '',
    euOnly: false,
    recruitableOnly: true,
    shortlistOnly: false,
    myClubOnly: false,
    freeOnly: false,
    listedOnly: false,
    gameInterest: '',
    growthMin: '',
    growthMax: '',
    newOnly: false,
  });
  state.metaViewPos = null;
  Object.assign(f, {
    search: '',
    nat: '',
    div: '',
    gender: '',
    pos: [],
    posMinProf: 15,
    ageMin: 0,
    ageMax: 99,
    caMin: 0,
    caMax: 999,
    paMin: 0,
    paMax: 999,
    metaMin: 0,
    metaMax: 99,
    metaPaMin: 0,
    metaPaMax: 99,
    transferStatus: '',
    contract: '',
    staffRole: '',
    euOnly: false,
    recruitableOnly: true,
    shortlistOnly: false,
    myClubOnly: false,
    freeOnly: false,
    listedOnly: false,
    gameInterest: '',
    growthMin: null,
    growthMax: null,
    newOnly: false,
  });
  clearRemovedFilters();
  applyFilters();
}

function clearRemovedFilters(): void {
  Object.assign(f, {
    heightMin: 0,
    heightMax: 999,
    foot: '',
    valueMax: null,
    feeMax: null,
    wageMax: null,
    wonderkidOnly: false,
    role: '',
    advF: [],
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
  Object.assign(f, preset.filters);
  clearRemovedFilters();
  state.metaViewPos = normalizeMetaPosition(preset.metaViewPos);
  if (preset.histPeriod) state.histPeriod = preset.histPeriod;
  Object.assign(filters, {
    search: String(f.search ?? ''), pos: Array.isArray(f.pos) ? [...f.pos] : [],
    posMinProf: String(f.posMinProf ?? 15), ageMin: String(f.ageMin ?? 0),
    ageMax: f.ageMax === 99 ? '' : String(f.ageMax ?? ''), caMin: String(f.caMin ?? 0),
    caMax: f.caMax === 999 ? '' : String(f.caMax ?? ''), paMin: String(f.paMin ?? 0),
    paMax: f.paMax === 999 ? '' : String(f.paMax ?? ''), metaMin: String(f.metaMin ?? 0),
    metaMax: f.metaMax === 99 ? '' : String(f.metaMax ?? ''), metaPaMin: String(f.metaPaMin ?? 0),
     metaPaMax: f.metaPaMax === 99 ? '' : String(f.metaPaMax ?? ''), nat: String(f.nat ?? ''), div: String(f.div ?? ''),
     gender: String(f.gender ?? ''), transferStatus: String(f.transferStatus ?? ''),
     contract: String(f.contract ?? ''), staffRole: String(f.staffRole ?? ''),
     euOnly: Boolean(f.euOnly), recruitableOnly: Boolean(f.recruitableOnly),
    shortlistOnly: Boolean(f.shortlistOnly), myClubOnly: Boolean(f.myClubOnly), freeOnly: Boolean(f.freeOnly),
    listedOnly: Boolean(f.listedOnly), gameInterest: String(f.gameInterest ?? ''),
    growthMin: f.growthMin == null ? '' : String(f.growthMin),
    growthMax: f.growthMax == null ? '' : String(f.growthMax), newOnly: Boolean(f.newOnly),
  });
  void loadHistory().then(applyFilters);
}

function deletePreset(): void {
  if (!selectedPreset.value) return;
  savedFilters.value = savedFilters.value.filter((item) => item.name !== selectedPreset.value);
  selectedPreset.value = '';
  persistSavedFilters();
}

onBeforeUnmount(() => window.clearTimeout(commitTimer));
defineExpose({ checkSelected, checking, progress });
const wailsHost = window.api?.host === 'wails';
</script>

<template>
  <aside
    class="flex h-full min-h-0 w-full flex-col gap-3 overflow-y-auto rounded-md border border-slate-700 bg-slate-900 p-3 text-xs"
  >
    <!-- SEARCH -->
    <section class="flex flex-col gap-1.5">
      <h3 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
        Search
        <span v-if="active.search" class="h-1.5 w-1.5 rounded-full bg-emerald-400"></span>
      </h3>
      <UiInput
        v-model="filters.search"
        class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full"
        placeholder="Search name or club"
        @input="commit()"
      />
    </section>

    <section class="flex flex-col gap-1.5">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Saved filters</h3>
      <UiSelect v-model="selectedPreset" :options="savedFilterOptions" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full" aria-label="Saved filter presets" />
      <div class="flex gap-1.5">
        <UiButton type="button" class="flex-1 rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-white/5" @click="savePreset">Save current</UiButton>
        <UiButton type="button" class="flex-1 rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-white/5 disabled:opacity-40" :disabled="!selectedPreset" @click="loadPreset">Load</UiButton>
      <UiButton type="button" class="rounded border border-slate-700 px-2 py-1 text-xs text-slate-300 hover:bg-white/5 disabled:opacity-40" :disabled="!selectedPreset" title="Delete saved filter" @click="deletePreset"><UiIcon name="trash" /></UiButton>
      </div>
    </section>

    <!-- META FOR POSITION -->
    <section v-if="!staffMode" class="flex flex-col gap-1.5">
      <h3 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
        Meta for position
        <span v-if="active.metaView" class="h-1.5 w-1.5 rounded-full bg-emerald-400"></span>
      </h3>
      <UiSelect
        :model-value="state.metaViewPos ?? ''"
        :options="metaPositionOptions"
        class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full"
        aria-label="Meta position"
        @update:model-value="onMetaViewChange"
      />
    </section>

    <!-- POSITION -->
    <section v-if="!staffMode" class="flex flex-col gap-1.5">
      <h3 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
        Position
        <span v-if="active.position" class="h-1.5 w-1.5 rounded-full bg-emerald-400"></span>
      </h3>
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
      <label class="mt-0.5 flex items-center justify-between gap-2 text-xs text-slate-400">
        Min. proficiency
        <UiInput
          v-model="filters.posMinProf"
          type="number"
          min="1"
          max="20"
          step="1"
          class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-14"
          @input="commit()"
          @change="commitNow()"
        />
      </label>
    </section>

    <!-- QUALITY & AGE -->
    <section class="flex flex-col gap-1.5">
      <h3 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
        Quality &amp; age
        <span v-if="active.quality" class="h-1.5 w-1.5 rounded-full bg-emerald-400"></span>
      </h3>

      <div class="flex flex-col gap-1 text-xs text-slate-400">
        <span>Age</span>
        <div class="flex items-center gap-1">
          <UiInput v-model="filters.ageMin" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Min" @input="commit()" />
          <span class="text-slate-600">–</span>
          <UiInput v-model="filters.ageMax" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Max" @input="commit()" />
        </div>
      </div>

      <div class="flex flex-col gap-1 text-xs text-slate-400">
        <span>CA</span>
        <div class="flex items-center gap-1">
          <UiInput v-model="filters.caMin" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Min" @input="commit()" />
          <span class="text-slate-600">–</span>
          <UiInput v-model="filters.caMax" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Max" @input="commit()" />
        </div>
      </div>

      <div class="flex flex-col gap-1 text-xs text-slate-400">
        <span>PA</span>
        <div class="flex items-center gap-1">
          <UiInput v-model="filters.paMin" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Min" @input="commit()" />
          <span class="text-slate-600">–</span>
          <UiInput v-model="filters.paMax" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Max" @input="commit()" />
        </div>
      </div>

      <div v-if="!staffMode" class="flex flex-col gap-1 text-xs text-slate-400">
        <span>Meta</span>
        <div class="flex items-center gap-1">
          <UiInput v-model="filters.metaMin" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Min" @input="commit()" />
          <span class="text-slate-600">–</span>
          <UiInput v-model="filters.metaMax" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Max" @input="commit()" />
        </div>
      </div>
      <div v-if="!staffMode" class="flex flex-col gap-1 text-xs text-slate-400">
        <span>PA-meta</span>
        <div class="flex items-center gap-1">
          <UiInput v-model="filters.metaPaMin" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Min" @input="commit()" />
          <span class="text-slate-600">–</span>
          <UiInput v-model="filters.metaPaMax" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" inputmode="numeric" placeholder="Max" @input="commit()" />
        </div>
      </div>

    </section>

    <!-- STAFF ROLE (staff only) -->
    <section v-if="staffMode" class="flex flex-col gap-1.5">
      <h3 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
        Staff role
        <span v-if="active.staffRole" class="h-1.5 w-1.5 rounded-full bg-emerald-400"></span>
      </h3>
      <UiSelect v-model="filters.staffRole" :options="staffRoleOptions" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full" aria-label="Staff role" @update:model-value="commitNow" />
      <label class="flex cursor-pointer items-center gap-2 text-slate-300">
        <UiCheckbox v-model="filters.recruitableOnly" aria-label="Hide non-recruitable" @change="commitNow()" />
        Hide non-recruitable
      </label>
    </section>
    <!-- FINANCIAL -->
    <section v-if="!staffMode && historyReady" class="flex flex-col gap-1.5">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Development</h3>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        History period
        <UiSelect
          :model-value="state.histPeriod"
          :options="historyOptions"
          class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full"
          aria-label="History period"
          @update:model-value="onHistoryPeriodChange"
        />
      </label>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        Growth
        <span class="flex items-center gap-1">
          <UiInput v-model="filters.growthMin" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" placeholder="Min" @input="commit()" />
          <UiInput v-model="filters.growthMax" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1" placeholder="Max" @input="commit()" />
        </span>
      </label>
      <label class="flex cursor-pointer items-center gap-2 text-slate-300">
        <UiCheckbox v-model="filters.newOnly" aria-label="Only new players" @change="commitNow()" />
        Only new players
      </label>
    </section>

    <!-- ORIGIN -->
    <section class="flex flex-col gap-1.5">
      <h3 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
        Origin
        <span v-if="active.origin" class="h-1.5 w-1.5 rounded-full bg-emerald-400"></span>
      </h3>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        Nationality
        <UiInput v-model="filters.nat" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full" placeholder="Netherlands" @input="commit()" />
      </label>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        Division / competition
        <div class="relative">
          <UiInput
            id="division-filter"
            v-model="filters.div"
            class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full"
            placeholder="Premier League"
            role="combobox"
            aria-autocomplete="list"
            aria-controls="division-filter-options"
            :aria-expanded="divisionSuggestionsOpen"
            :aria-activedescendant="highlightedDivision >= 0 ? `division-option-${highlightedDivision}` : undefined"
            @input="commit(); openDivisionSuggestions()"
            @focus="openDivisionSuggestions"
            @blur="closeDivisionSuggestions"
            @keydown="onDivisionKeydown"
          />
          <div
            v-if="divisionSuggestionsOpen && filteredDivisionOptions.length"
            id="division-filter-options"
             class="absolute left-0 right-0 top-full z-20 mt-1 max-h-56 overflow-y-auto rounded border border-slate-700 bg-slate-900 p-1 shadow-lg"
            role="listbox"
          >
            <div v-if="!filters.div.trim()" class="px-2 py-1 text-xs font-semibold text-slate-500">
              Active leagues
            </div>
            <UiButton
              v-for="(division, index) in filteredDivisionOptions"
              :id="`division-option-${index}`"
              :key="division.name"
              type="button"
              role="option"
              :aria-selected="highlightedDivision === index"
              :class="{ 'bg-emerald-400/20': highlightedDivision === index }"
              class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left text-xs text-slate-200 hover:bg-emerald-400/20"
              @mousedown.prevent="selectDivision(division.name)"
              @mouseenter="highlightedDivision = index"
            >
              <span class="truncate">{{ division.name }}</span>
               <span class="shrink-0 text-xs tabular-nums text-slate-500">{{ division.playerCount.toLocaleString() }}</span>
            </UiButton>
          </div>
        </div>
      </label>
      <label class="flex cursor-pointer items-center gap-2 text-slate-300">
        <UiCheckbox v-model="filters.euOnly" aria-label="EU/EEA only" @change="commitNow()" />
        EU/EEA only
      </label>
    </section>

    <!-- AVAILABILITY -->
    <section class="flex flex-col gap-1.5">
      <h3 class="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider text-slate-500">
        Availability
        <span v-if="active.availability" class="h-1.5 w-1.5 rounded-full bg-emerald-400"></span>
      </h3>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        Gender
        <UiSelect v-model="filters.gender" :options="genderOptions" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full" aria-label="Gender" @update:model-value="commitNow" />
      </label>
      <label v-if="!staffMode" class="flex flex-col gap-1 text-xs text-slate-400">
        Transfer status
        <UiSelect v-model="filters.transferStatus" :options="transferOptions" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full" aria-label="Transfer status" @update:model-value="commitNow" />
      </label>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        Contract
        <UiSelect v-model="filters.contract" :options="contractOptions" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full" aria-label="Contract" @update:model-value="commitNow" />
      </label>
      <label v-if="!staffMode" class="flex flex-col gap-1 text-xs text-slate-400">
        Interest
        <UiSelect
          v-model="filters.gameInterest"
          :options="interestSelectOptions"
          :disabled="!interestOptions.length"
          class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full"
          aria-label="Interest"
          @update:model-value="commitNow"
        />
      </label>
      <div v-if="!wailsHost && !staffMode && (props.mode === 'players' || props.mode === 'shortlist')" class="flex flex-col gap-1">
        <UiButton
          class="w-full justify-start"
          :disabled="!props.selectedIds?.size || checking"
          :loading="checking"
          @click="checkSelected"
        >
          {{ progress || `Check interest (${props.selectedIds?.size || 0})` }}
        </UiButton>
        <p class="text-[11px] leading-relaxed text-slate-400">
          Estimated interest in {{ state.meta.myClub }}. No shortlist needed.
        </p>
        <label class="text-xs text-slate-400">
          Interest type
          <UiSelect v-model="state.interestKind" :options="[{value: 'transfer', label: 'Transfer'}, {value: 'loan', label: 'Loan'}]" aria-label="Interest type" />
        </label>
        <UiButton v-if="checking" @click="stopChecks">Stop after current batch</UiButton>
        <div class="max-h-48 overflow-y-auto text-xs text-slate-300" role="status">
          <p v-for="(report, index) in reports" :key="index" class="py-1">{{ report }}</p>
        </div>
      </div>
       <label v-if="!staffMode && props.mode !== 'myplayer'" class="flex cursor-pointer items-center gap-2 text-slate-300">
          <UiCheckbox v-model="filters.myClubOnly" aria-label="My club" @change="commitNow()" />
         My club
       </label>
       <label v-if="!staffMode && props.mode !== 'shortlist'" class="flex cursor-pointer items-center gap-2 text-slate-300">
          <UiCheckbox v-model="filters.shortlistOnly" aria-label="Shortlist only" @change="commitNow()" />
         Shortlist only
       </label>
      <label v-if="!staffMode" class="flex cursor-pointer items-center gap-2 text-slate-300" title="Listed for transfer or loan">
        <UiCheckbox v-model="filters.listedOnly" aria-label="Listed only" @change="commitNow()" />
        Listed only
      </label>
      <label v-if="!staffMode" class="flex cursor-pointer items-center gap-2 text-slate-300">
        <UiCheckbox v-model="filters.freeOnly" aria-label="Free agents only" @change="commitNow()" />
        Free agents only
      </label>
    </section>

    <UiButton
      class="mt-1 rounded border border-slate-700 px-2 py-1.5 text-xs text-slate-300 hover:bg-white/5"
      @click="reset"
    >
      Clear filters
    </UiButton>
  </aside>
</template>

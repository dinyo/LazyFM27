<script setup lang="ts">
import { computed, reactive, ref, shallowRef, toRaw, watch } from 'vue';
import { activeWatch } from '../lib/activeWatch';
import ClubFilterSidebar from '../components/ClubFilterSidebar.vue';
import DataTable from '../components/DataTable.vue';
import type { Column } from '../components/DataTable.vue';
import { state } from '../stores/state';
import UiButton from '../components/ui/UiButton.vue';
import { metaRevision, metaScore, metaPaScore } from '../lib/models';
import {
  clubColumns, clubKey, clubMoneyText, clubNation, filterClubs,
  calculateClubBestXi, indexPlayersByClub, squadForClub, metricStats,
  type Club, type ClubColumn, type ClubFilters, type ClubRange,
} from '../lib/analysis';

defineOptions({ name: 'ClubsView' });

const filters = reactive<ClubFilters>({
  name: '',
  nation: '',
  division: '',
  ranges: {},
});
const useGoClubFilter = computed(() => {
  state.dataReady;
  return window.api?.host === 'wails' && !metaKeys.has(clubSortKey.value) &&
    !Object.entries(filters.ranges).some(([key, range]) =>
      metaKeys.has(key) && range && (range.min !== '' || range.max !== ''));
});
const goClubOrder = ref<string[] | null>(null);
const goClubFacets = ref<Record<string, any> | null>(null);
let clubFilterRevision = 0;
let clubFacetRevision = 0;
const clubSortKey = ref('');
const clubSortDirection = ref<1 | -1>(1);
const goClubOrderActive = computed(() => useGoClubFilter.value);
const remoteClubs = shallowRef<Club[]>([]);
let cachedClubsKey = '';
let cachedClubs: Club[] | null = null;
activeWatch(watch(
  () => [state.dataReady, state.dumpStamp, window.api?.host] as const,
  async ([ready, stamp]) => {
    if (!ready || window.api?.host !== 'wails' || !window.api?.loadDomainClubs) return;
    const key = String(stamp || '');
    if (cachedClubs && key === cachedClubsKey) {
      remoteClubs.value = cachedClubs;
      return;
    }
    try {
      const rows = await window.api.loadDomainClubs();
      if (Array.isArray(rows)) {
        remoteClubs.value = rows as Club[];
        cachedClubs = rows as Club[];
        cachedClubsKey = key;
      }
    } catch {
      remoteClubs.value = [];
    }
  },
  { immediate: true },
));
let cachedClubOrderKey = '';
let cachedClubOrder: string[] | null = null;

function changeClubSort(key: string, direction: 1 | -1): void {
  clubSortKey.value = key;
  clubSortDirection.value = direction;
}

const metaKeys = new Set(['bestXi', 'avgMeta', 'avgPaMeta']);
type ClubMeta = { bestXi: number | null; avgMeta: number | null; avgPaMeta: number | null };
const calculated = ref(new Map<string, ClubMeta>());
const selectedIds = ref(new Set<number>());
const calculating = ref(false);
const calculationNote = ref('');
const playerIndex = computed(() => indexPlayersByClub(toRaw(state.players)));
const allColumns: ClubColumn[] = [
  ...clubColumns(),
  ...[
    ['bestXi', 'Best XI Meta'],
    ['avgMeta', 'Avg Meta'],
    ['avgPaMeta', 'Avg PA Meta'],
  ].map(([key, label]) => ({
    key, label, num: true,
    get: (club: Club) => calculated.value.get(clubKey(club))?.[key as keyof ClubMeta] ?? null,
  })),
];

watch(
  () => [state.dumpStamp, state.players, metaRevision, state.profThreshold],
  () => {
    calculated.value = new Map();
    calculationNote.value = '';
  },
  { flush: 'sync' },
);

async function calculateSelected(): Promise<void> {
  const targets = clubs.value.filter((club) => selectedIds.value.has(Number(club.id)));
  if (!targets.length || calculating.value) return;
  calculating.value = true;
  calculationNote.value = '';
  const source = calculated.value;
  try {
    if (window.api?.host === 'wails' && window.api.calculateClubMeta) {
      const remote = await window.api.calculateClubMeta({
        keys: targets.map(clubKey),
        threshold: state.profThreshold,
      });
      if (calculated.value !== source) return;
      const results = new Map(source);
      for (const club of targets) {
        const key = clubKey(club);
        results.set(key, {
          bestXi: remote?.[key]?.bestXi ?? null,
          avgMeta: remote?.[key]?.avgMeta ?? null,
          avgPaMeta: remote?.[key]?.avgPaMeta ?? null,
        });
      }
      calculated.value = results;
      calculationNote.value = `${targets.length} club(s) calculated. Missing player data or an incomplete XI remains blank.`;
      return;
    }
    // Let the button repaint before running the on-demand lineup solver.
    await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
    const results = new Map(source);
    for (const club of targets) {
      if (calculated.value !== source) return;
      const squad = squadForClub(club, playerIndex.value);
      const best = squad.length ? calculateClubBestXi(club, playerIndex.value, state.profThreshold) : null;
      results.set(clubKey(club), {
        bestXi: best?.filled === 11 ? best.average : null,
        avgMeta: metricStats(squad, (player) => metaScore(player))?.average ?? null,
        avgPaMeta: metricStats(squad, (player) => metaPaScore(player))?.average ?? null,
      });
      await new Promise<void>((resolve) => requestAnimationFrame(() => resolve()));
    }
    if (calculated.value !== source) return;
    calculated.value = results;
    calculationNote.value = `${targets.length} club(s) calculated. Missing player data or an incomplete XI remains blank.`;
  } catch (error) {
    calculationNote.value = `Could not calculate Meta: ${String(error)}`;
  } finally {
    calculating.value = false;
  }
}
const clubValueCache = new WeakMap<object, Map<string, unknown>>();

function valueOf(club: Club, column: ClubColumn): unknown {
  if (metaKeys.has(column.key)) return column.get(club);
  let values = clubValueCache.get(club);
  if (!values) {
    values = new Map<string, unknown>();
    clubValueCache.set(club, values);
  }
  if (values.has(column.key)) return values.get(column.key);
  const value = column.get(club);
  values.set(column.key, value);
  return value;
}

const clubs = computed<Club[]>(() => {
  const loaded = (window.api?.host === 'wails' && window.api?.loadDomainClubs
    ? remoteClubs.value
    : toRaw(state.clubs || [])) as Club[];
  if (loaded.length) return loaded;

  // Older dumps can be marked as adapted while still lacking a club catalog.
  // Keep the Club tab useful by rebuilding the minimal catalog from players.
  const byName = new Map<string, Club>();
  const usedIds = new Set<number>();
  for (const player of toRaw(state.players || []) as any[]) {
    for (const key of ['clubId', 'ownerClubId']) {
      const id = Number(player[key]);
      if (Number.isSafeInteger(id) && id > 0) usedIds.add(id);
    }
  }
  let nextId = 1;
  const nextFreeId = () => {
    while (usedIds.has(nextId)) nextId++;
    usedIds.add(nextId);
    return nextId++;
  };

  for (const player of toRaw(state.players || []) as any[]) {
    for (const [field, idField] of [['club', 'clubId'], ['ownerClub', 'ownerClubId']] as const) {
      const name = String(player[field] || '').trim();
      if (!name) continue;
      const key = name.toLocaleLowerCase();
      const existing = byName.get(key);
      if (existing) {
        if (!existing.div && player.div) existing.div = player.div;
        const reputation = Number(player.clubRep);
        if (Number.isFinite(reputation) && reputation > Number(existing.reputation || 0)) {
          existing.reputation = reputation;
        }
        continue;
      }

      const id = Number(player[idField]);
      const club: Club = {
        id: Number.isSafeInteger(id) && id > 0 ? id : nextFreeId(),
        name,
        div: player.div || null,
        nation: player.clubNation || clubNation({ div: player.div }),
        reputation: Number.isFinite(Number(player.clubRep)) ? Number(player.clubRep) : undefined,
        _fm27Synthetic: true,
      };
      byName.set(key, club);
    }
  }
  return [...byName.values()];
});

const clubOrderCache = new Map<string, string[]>();

activeWatch(watch(
  () => {
    const stamp = state.dumpStamp;
    const sortKey = clubSortKey.value;
    const sortDir = clubSortDirection.value;
    const ready = state.dataReady;
    const go = useGoClubFilter.value;
    const filtersJson = JSON.stringify(filters);
    const requestKey = `${stamp}:${sortKey}:${sortDir}:${filtersJson}`;
    const cached = go && clubOrderCache.get(requestKey);
    return {
      filters: JSON.parse(filtersJson) as ClubFilters,
      stamp,
      sortKey,
      sortDir,
      ready,
      go,
      requestKey,
      cachedOrder: cached && cached !== goClubOrder.value ? cached : null,
    };
  },
  async (request) => {
    const revision = ++clubFilterRevision;
    if (request.cachedOrder) {
      goClubOrder.value = request.cachedOrder;
      return;
    }
    // Keep the previous rows on screen while Go recomputes: clearing to null
    // here flashes an empty table, and on every KeepAlive reactivation the
    // watcher replays and would clear again. Only clear on a new dump.
    if (request.go && cachedClubOrderKey && !request.requestKey.startsWith(cachedClubOrderKey.split(':')[0] + ':')) {
      goClubOrder.value = null;
    }
    if (!request.go || !request.ready || !window.api?.filterDomainClubs) return;
    try {
      const keys = await window.api.filterDomainClubs({
        filters: request.filters,
        sortKey: request.sortKey,
        sortDir: request.sortDir,
      });
      if (revision === clubFilterRevision && Array.isArray(keys)) {
        const order = keys.map(String);
        goClubOrder.value = order;
        cachedClubOrder = order;
        cachedClubOrderKey = request.requestKey;
        clubOrderCache.set(request.requestKey, order);
        if (clubOrderCache.size > 16) {
          clubOrderCache.delete(clubOrderCache.keys().next().value as string);
        }
      }
    } catch {
      if (revision === clubFilterRevision) {
        goClubOrder.value = null;
      }
    }
  },
  { deep: true, immediate: true },
));
let cachedFacetsKey = '';
let cachedFacets: Record<string, any> | null = null;

activeWatch(watch(
  () => [useGoClubFilter.value, state.dataReady, state.dumpStamp] as const,
  async ([useGo, ready, stamp]) => {
    const revision = ++clubFacetRevision;
    const facetKey = String(stamp || '');
    if (useGo && cachedFacets && cachedFacetsKey === facetKey) {
      goClubFacets.value = cachedFacets;
      return;
    }
    // Keep previous facets while refetching instead of blanking the sidebar
    // on every tab round-trip (KeepAlive resume replays this watcher).
    if (!useGo || !ready || !window.api?.domainClubFacets) return;
    try {
      const facets = await window.api.domainClubFacets();
      if (revision === clubFacetRevision && useGoClubFilter.value && state.dataReady) {
        goClubFacets.value = facets;
        cachedFacets = facets;
        cachedFacetsKey = facetKey;
      }
    } catch {
      if (revision === clubFacetRevision) goClubFacets.value = null;
    }
  },
  { immediate: true },
));
const availableClubColumnKeys = computed<Set<string>>(() => {
  const found = new Set<string>(['name', 'nation']);
  const check = allColumns.filter((column) => column.key !== 'name' && column.key !== 'nation' && !metaKeys.has(column.key));
  if (clubs.value.length && check.length) {
    for (const club of clubs.value) {
      for (const column of check) {
        if (found.has(column.key)) continue;
        const value = valueOf(club, column);
        if (value != null && value !== '') found.add(column.key);
      }
      if (found.size >= check.length + 2) break;
    }
  }
  return found;
});
const columns = computed(() =>
  allColumns.filter((column) =>
    column.key === 'name' ||
    column.key === 'nation' ||
    metaKeys.has(column.key) ||
    availableClubColumnKeys.value.has(column.key),
  ),
);
const tableColumns = computed<Column[]>(() => {
  calculated.value;
  return columns.value.map((column) => ({
  key: column.key,
  label: column.label,
  width: column.key === 'name' ? 190 : 130,
  sticky: column.key === 'name',
  align: column.num || column.money ? 'right' : 'left',
  sortValue: (club: Club) => valueOf(club, column),
  format: (_value: unknown, club: Club) => cell(club, column),
  }));
});
const activeRanges = computed(() => {
  const ranges: Array<{ column: ClubColumn; range: ClubRange }> = [];
  for (const [key, range] of Object.entries(filters.ranges)) {
    if (!range || (range.min === '' && range.max === '')) continue;
    const column = allColumns.find((candidate) => candidate.key === key);
    if (column) ranges.push({ column, range });
  }
  return ranges;
});
const clubsByKey = computed(() => {
  const byKey = new Map<string, Club>();
  for (const club of clubs.value) byKey.set(clubKey(club), club);
  return byKey;
});
const visible = computed(() => {
  if (useGoClubFilter.value) {
    if (!goClubOrder.value) return [];
    const byKey = clubsByKey.value;
    return goClubOrder.value!.map((key) => byKey.get(key)).filter((club): club is Club => !!club);
  }
  const filtered = filterClubs(clubs.value, filters);
  const ranges = activeRanges.value;
  if (!ranges.length) return filtered;
  return filtered.filter((club) =>
    ranges.every(({ column, range }) => {
      const value = valueOf(club, column);
      if (value == null) return false;
      return (!range.min || Number(value) >= Number(range.min)) &&
        (!range.max || Number(value) <= Number(range.max));
    }),
  );
});
const nations = computed(() => {
  if (useGoClubFilter.value) {
    return Array.isArray(goClubFacets.value?.nations) ? goClubFacets.value.nations : [];
  }
  return [...new Set(clubs.value.map(clubNation).filter(Boolean))].sort();
});
const divisions = computed(() => {
  if (useGoClubFilter.value) {
    return Array.isArray(goClubFacets.value?.divisions) ? goClubFacets.value.divisions : [];
  }
  return [...new Set(clubs.value.map((c) => String(c.div || c.league || '')).filter(Boolean))].sort();
});
const activeDivisions = computed(() => {
  if (useGoClubFilter.value) {
    return Array.isArray(goClubFacets.value?.activeDivisions) ? goClubFacets.value.activeDivisions : [];
  }
  const counts = new Map<string, number>();
  for (const player of toRaw(state.players || []) as any[]) {
    const division = String(player.div || '').trim();
    if (division) counts.set(division, (counts.get(division) || 0) + 1);
  }
  return [...counts.entries()]
    .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
    .map(([division]) => division);
});

function cell(club: Club, column: ClubColumn): string {
  const value = valueOf(club, column);
  if (value == null || value === '') return '–';
  if (column.money) return clubMoneyText(value);
  if (typeof value === 'number') return value.toLocaleString('en-GB', { maximumFractionDigits: 2 });
  return String(value);
}

</script>

<template>
  <section class="flex h-full min-h-0 gap-3">
    <div class="flex w-64 shrink-0 flex-col gap-2">
      <ClubFilterSidebar
        :model-value="filters"
        :nations="nations"
        :divisions="divisions"
        :active-divisions="activeDivisions"
        :columns="columns"
      />
    </div>

    <div class="flex min-h-0 min-w-0 flex-1 flex-col gap-3">
      <header class="flex flex-wrap items-center justify-between gap-3">
          <div>
          <h1 class="text-lg font-semibold text-slate-100">Clubs</h1>
          <p class="text-xs text-slate-400">Club overview. Use the filters on the left to find a club quickly.</p>
          <p class="mt-1 text-xs text-slate-500">Select clubs (Ctrl/Shift for multiple), then calculate. Averages use all loaded players currently at the club; Best XI requires 11 eligible players.</p>
          <p v-if="calculationNote" class="mt-1 text-xs text-slate-400" role="status">{{ calculationNote }}</p>
        </div>
        <UiButton :disabled="!selectedIds.size || calculating" @click="calculateSelected">
          {{ calculating ? 'Calculating…' : `Calculate Meta (${selectedIds.size})` }}
        </UiButton>
      </header>

      <!-- A flex column wrapper keeps DataTable's root height-constrained so its
           scroller stays a fixed viewport and the row window stays ~40 rows.
           A plain block div here lets the scroller grow to all 4008 rows, which
           defeats virtual scrolling and makes every sort/filter take seconds. -->
      <div class="flex min-h-0 flex-1 flex-col">
        <DataTable
          :columns="tableColumns"
          :rows="visible"
          storage-key="clubs"
          selectable
          v-model:selected-ids="selectedIds"
          :external-order="goClubOrderActive"
          @sort-change="changeClubSort"
        />
      </div>
    </div>
  </section>
</template>

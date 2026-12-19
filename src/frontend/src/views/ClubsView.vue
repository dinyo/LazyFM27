<script setup lang="ts">
import { computed, reactive, ref, toRaw, watch } from 'vue';
import ClubFilterSidebar from '../components/ClubFilterSidebar.vue';
import UiButton from '../components/ui/UiButton.vue';
import UiIcon from '../components/ui/UiIcon.vue';
import DataTable from '../components/DataTable.vue';
import type { Column } from '../components/DataTable.vue';
import { state } from '../stores/state';
import {
  clubColumns, clubKey, clubMoneyText, filterClubs,
  type Club, type ClubColumn, type ClubFilters, type ClubRange,
} from '../lib/analysis';

defineOptions({ name: 'ClubsView' });

const filters = reactive<ClubFilters>({
  name: '',
  nation: '',
  division: '',
  ranges: {},
});
const showFilters = ref(true);
const useGoClubFilter = computed(() => {
  state.dataReady;
  return window.api?.host === 'wails';
});
const goClubOrder = ref<string[] | null>(null);
const goClubFacets = ref<Record<string, any> | null>(null);
let clubFilterRevision = 0;
let clubFacetRevision = 0;
const clubSortKey = ref('');
const clubSortDirection = ref<1 | -1>(1);
const goClubOrderActive = computed(() => useGoClubFilter.value);

function changeClubSort(key: string, direction: 1 | -1): void {
  clubSortKey.value = key;
  clubSortDirection.value = direction;
}

const allColumns = clubColumns();
const clubValueCache = new WeakMap<object, Map<string, unknown>>();

function valueOf(club: Club, column: ClubColumn): unknown {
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
  const loaded = toRaw(state.clubs || []) as Club[];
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
        nation: player.clubNation || null,
        reputation: Number.isFinite(Number(player.clubRep)) ? Number(player.clubRep) : undefined,
        _fm27Synthetic: true,
      };
      byName.set(key, club);
    }
  }
  return [...byName.values()];
});

watch(
  () => ({
    filters: JSON.parse(JSON.stringify(filters)),
    keys: clubs.value.map(clubKey),
    stamp: state.dumpStamp,
    sortKey: clubSortKey.value,
    sortDir: clubSortDirection.value,
    ready: state.dataReady,
    go: useGoClubFilter.value,
  }),
  async (request) => {
    const revision = ++clubFilterRevision;
    goClubOrder.value = null;
    if (!request.go || !request.ready || !window.api?.filterDomainClubs) return;
    try {
      const keys = await window.api.filterDomainClubs({
        filters: request.filters,
        sortKey: request.sortKey,
        sortDir: request.sortDir,
      });
      if (revision === clubFilterRevision && Array.isArray(keys)) {
        goClubOrder.value = keys.map(String);
      }
    } catch {
      if (revision === clubFilterRevision) {
        goClubOrder.value = null;
      }
    }
  },
  { deep: true, immediate: true },
);
watch(
  () => [useGoClubFilter.value, state.dataReady, state.dumpStamp] as const,
  async ([useGo, ready]) => {
    const revision = ++clubFacetRevision;
    goClubFacets.value = null;
    if (!useGo || !ready || !window.api?.domainClubFacets) return;
    try {
      const facets = await window.api.domainClubFacets();
      if (revision === clubFacetRevision && useGoClubFilter.value && state.dataReady) {
        goClubFacets.value = facets;
      }
    } catch {
      if (revision === clubFacetRevision) goClubFacets.value = null;
    }
  },
  { immediate: true },
);
const columns = computed(() =>
  allColumns.filter((column) =>
    column.key === 'name' ||
    clubs.value.some((club) => {
      const value = valueOf(club, column);
      return value != null && value !== '';
    }),
  ),
);
const tableColumns = computed<Column[]>(() => columns.value.map((column) => ({
  key: column.key,
  label: column.label,
  width: column.key === 'name' ? 190 : 130,
  sticky: column.key === 'name',
  align: column.num || column.money ? 'right' : 'left',
  sortValue: (club: Club) => valueOf(club, column),
  format: (_value: unknown, club: Club) => cell(club, column),
})));
const activeRanges = computed(() => {
  const ranges: Array<{ column: ClubColumn; range: ClubRange }> = [];
  for (const [key, range] of Object.entries(filters.ranges)) {
    if (!range || (range.min === '' && range.max === '')) continue;
    const column = allColumns.find((candidate) => candidate.key === key);
    if (column) ranges.push({ column, range });
  }
  return ranges;
});
const visible = computed(() => {
  if (useGoClubFilter.value) {
    if (!goClubOrder.value) return [];
    const byKey = new Map(clubs.value.map((club) => [clubKey(club), club]));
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
  return [...new Set(clubs.value.map((c) => String(c.nation || '')).filter(Boolean))].sort();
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
    <div class="flex shrink-0 flex-col gap-2" :class="showFilters ? 'w-64' : 'w-auto'">
      <UiButton class="justify-between gap-3" :class="showFilters ? 'w-full' : ''" @click="showFilters = !showFilters">
        <span>{{ showFilters ? 'Hide filters' : 'Show filters' }}</span>
        <UiIcon :name="showFilters ? 'chevron-left' : 'chevron-right'" />
      </UiButton>
      <ClubFilterSidebar
        v-show="showFilters"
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
        </div>
      </header>

      <div class="min-h-0 flex-1">
        <DataTable
          :columns="tableColumns"
          :rows="visible"
          storage-key="clubs"
          :external-order="goClubOrderActive"
          @sort-change="changeClubSort"
        />
      </div>
    </div>
  </section>
</template>

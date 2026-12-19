<script setup lang="ts">
import UiCheckbox from '../components/ui/UiCheckbox.vue';
import UiButton from '../components/ui/UiButton.vue';
import UiIcon from '../components/ui/UiIcon.vue';
import { computed, ref, watch } from 'vue';
import { state, applyFilters, saveShortlist } from '../stores/state';
import DataTable from '../components/DataTable.vue';
import type { Column } from '../components/DataTable.vue';
import FilterSidebar from '../components/FilterSidebar.vue';
import { trialColumn } from '../lib/interestTrial';
import { minimumBidEstimate, minimumBidEstimateTitle } from '../lib/transferEstimate';
import FilterChips from '../components/FilterChips.vue';
import BulkBar from '../components/BulkBar.vue';
import PlayerPreview from '../components/PlayerPreview.vue';
import EmptyState from '../components/EmptyState.vue';
import { fmtMoney, fmtWage, fmtDate } from '../lib/format';
import {
  natsLabel,
  positionLabel,
  divisionLabel,
  footLabel,
  fmtMeta,
  clubLabel,
  statusFlags,
  getAge,
  metaScore,
  metaPaScore,
  isEu,
  caGrowth,
  valueBefore,
} from '../lib/models';

withDefaults(defineProps<{ mode?: 'players' | 'myplayer' }>(), { mode: 'players' });

const columns = computed<Column[]>(() => [
  { key: 'sl', label: 'Shortlist', width: 34, star: true },
  { key: 'name', label: 'Name', width: 180, sticky: true },
  { key: 'age', label: 'Age', width: 50, align: 'right', format: (_v, row) => String(getAge(row) ?? '–') },
  { key: 'pos', label: 'Position', width: 95, format: (_v, row) => positionLabel(row) },
  { key: 'club', label: 'Club', width: 175, format: (_v, row) => clubLabel(row) },
  { key: 'div', label: 'Division', width: 190, defHidden: true, format: (_v, row) => divisionLabel(row) || '–' },
  { key: 'nat', label: 'Nationality', width: 115, format: (_v, row) => natsLabel(row) },
  { key: 'eu', label: 'EU', width: 42, format: (_v, row) => (isEu(row) ? 'Yes' : '–') },
  { key: 'ca', label: 'CA', width: 56, align: 'right', format: (v) => (v == null ? '–' : String(v)) },
  { key: 'pa', label: 'PA', width: 56, align: 'right', format: (v) => (v == null ? '–' : String(v)) },
  {
    key: 'growth',
    label: 'Growth',
    width: 74,
    align: 'right',
    format: (_v, row) => {
      const g = caGrowth(row);
      return g == null ? '–' : (g > 0 ? '+' : '') + String(g);
    },
  },
  {
    key: 'meta',
    label: 'Meta',
    width: 64,
    align: 'right',
    format: (_v, row) => {
      const m = metaScore(row);
      return fmtMeta(m);
    },
  },
  {
    key: 'metapa',
    label: 'Meta PA',
    width: 68,
    align: 'right',
    format: (_v, row) => {
      const m = metaPaScore(row);
      return fmtMeta(m);
    },
  },
  { key: 'valueBefore', label: 'Value before', width: 115, align: 'right', format: (_v, row) => fmtMoney(valueBefore(row)) },
  { key: 'value', label: 'Value', width: 155, align: 'right', format: (_v, row) => fmtMoney(row.value) },
  {
    key: 'minimumBidEstimate',
    label: 'Min bid (est.)',
    width: 140,
    align: 'right',
    format: (_v, row) => fmtMoney(minimumBidEstimate(row)?.amount),
    sortValue: row => minimumBidEstimate(row)?.amount ?? null,
    title: minimumBidEstimateTitle,
  },
  { key: 'minimumFeeReleaseClause', label: 'Minimum fee release clause', width: 190, align: 'right', format: (_v, row) => fmtMoney(row.minimumFeeReleaseClause) },
  { key: 'fee', label: 'Asking price', width: 175, align: 'right', format: (_v, row) => fmtMoney(row.fee) },
  { key: 'wage', label: 'Wage', width: 100, align: 'right', format: (_v, row) => fmtWage(row.wage) },
  ...(state.mode === 'myplayer' ? [{
    key: 'playingTimeHappiness',
    label: 'Playing time',
    width: 170,
    format: (_v: unknown, row: any) =>
      row.playingTimeHappiness == null ? '–' : String(row.playingTimeHappinessStatus || row.playingTimeHappiness),
  }] : []),
  { key: 'expires', label: 'Expires', width: 110, format: (_v, row) => fmtDate(row.expires) },
  trialColumn,
  { key: 'status', label: 'Status', width: 110, format: (_v, row) => statusFlags(row).join(', ') || '–' },
  { key: 'clubRep', label: 'Club Rep', width: 85, align: 'right', defHidden: true },
  { key: 'worldRep', label: 'World Rep', width: 85, align: 'right', defHidden: true },
  { key: 'height', label: 'Height', width: 70, align: 'right', defHidden: true, format: (v) => (v ? v + ' cm' : '–') },
  { key: 'foot', label: 'Foot', width: 75, defHidden: true, format: (_v, row) => footLabel(row) },
]);

const rows = computed(() => {
  return (state.filtered as any[]) ?? [];
});
const selectedIds = ref<Set<number>>(new Set());
const sidebar = ref<InstanceType<typeof FilterSidebar>>();
const showFilters = ref(true);

watch(() => state.mode, () => applyFilters(), { immediate: true });

function addSelectedToShortlist(): void {
  if (!selectedIds.value.size) return;
  selectedIds.value.forEach((id) => state.shortlist.add(id));
  saveShortlist();
  selectedIds.value = new Set();
  state.selected = null;
}

function clearSelection(): void {
  selectedIds.value = new Set();
  state.selected = null;
}
const wailsHost = window.api?.host === 'wails';
</script>

<template>
  <section class="flex h-full min-h-0 gap-3">
    <div class="flex shrink-0 flex-col gap-2" :class="showFilters ? 'w-64' : 'w-auto'">
      <UiButton class="justify-between gap-3" :class="showFilters ? 'w-full' : ''" @click="showFilters = !showFilters">
        <span>{{ showFilters ? 'Hide filters' : 'Show filters' }}</span>
        <UiIcon :name="showFilters ? 'chevron-left' : 'chevron-right'" />
      </UiButton>
      <FilterSidebar v-show="showFilters" ref="sidebar" :mode="mode" :selected-ids="selectedIds" class="min-h-0 flex-1" />
    </div>
    <div class="flex min-h-0 min-w-0 flex-1 flex-col gap-2">
      <div v-if="state.mode === 'myplayer'" class="flex flex-wrap items-center gap-3 rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-300">
        <span class="font-semibold uppercase tracking-wide text-slate-500">My player teams</span>
        <label v-for="team in [{ key: 'first', label: 'First team' }, { key: 'res', label: 'Reserves' }, { key: 'youth', label: 'Youth' }]" :key="team.key" class="flex cursor-pointer items-center gap-1.5">
           <UiCheckbox v-model="state.myPlayerTeamFilter" :value="team.key" :aria-label="team.label" @change="applyFilters" />
          {{ team.label }}
        </label>
      </div>
      <FilterChips />
      <BulkBar :count="selectedIds.size" mode="players" @add="addSelectedToShortlist" @clear="clearSelection">
         <UiButton v-if="mode === 'players' && !wailsHost" :disabled="sidebar?.checking" @click="sidebar?.checkSelected()">
          {{ sidebar?.progress || 'Check interest' }}
        </UiButton>
      </BulkBar>
      <EmptyState v-if="!rows.length" message="No players match these filters. Try clearing the search." />
      <DataTable
        v-else
        :columns="columns"
        :rows="rows"
        storage-key="players"
        population="players"
        selectable
        :selected-ids="selectedIds"
        @update:selected-ids="selectedIds = $event"
      />
    </div>
    <PlayerPreview v-if="state.selected" :player="state.selected" @close="state.selected = null" />
  </section>
</template>

<script setup lang="ts">
import UiButton from '../components/ui/UiButton.vue';
import UiInput from '../components/ui/UiInput.vue';
import UiIcon from '../components/ui/UiIcon.vue';
import { computed, onUnmounted, ref } from 'vue';
import { state, loadGameShortlist, saveShortlist, remoteTableEnabled, remoteRowsRequest, remoteRowsKey } from '../stores/state';
import DataTable from '../components/DataTable.vue';
import RemoteRowsTable from '../components/RemoteRowsTable.vue';
import type { Column } from '../components/DataTable.vue';
import FilterSidebar from '../components/FilterSidebar.vue';
import FilterChips from '../components/FilterChips.vue';
import GetInterest from '../components/GetInterest.vue';
import PlayerPreview from '../components/PlayerPreview.vue';
import PreviewToggle from '../components/PreviewToggle.vue';
import { displayAllMeta, previewOpen } from '../lib/playerPreview';
import { allMetaColumns, metaPositionColumn } from '../lib/metaColumns';
import { interestColumns } from '../lib/interestTrial';
import EmptyState from '../components/EmptyState.vue';
import { fmtMoney, fmtWage, fmtDate } from '../lib/format';
import { fmtPlayingTime, playingTimeScore } from '../lib/playing-time';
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
  metaPositionColumn,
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
    label: 'PA Meta',
    title: () => 'Meta calculated from projected attributes using the formula selected in Settings',
    width: 68,
    align: 'right',
    format: (_v, row) => {
      const m = metaPaScore(row);
      return fmtMeta(m);
    },
  },
  { key: 'expires', label: 'Expires', width: 110, format: (_v, row) => fmtDate(row.expires) },
  { key: 'wage', label: 'Wage', width: 100, align: 'right', format: (_v, row) => fmtWage(row.wage) },
  { key: 'valueBefore', label: 'Value before', width: 115, align: 'right', defHidden: true, format: (_v, row) => fmtMoney(valueBefore(row)) },
  { key: 'value', label: 'Value', width: 155, align: 'right', format: (_v, row) => fmtMoney(row.value) },
  { key: 'minimumFeeReleaseClause', label: 'Min. Release Fee', width: 140, align: 'right', format: (_v, row) => fmtMoney(row.minimumFeeReleaseClause) },
  { key: 'fee', label: 'Asking price', width: 175, align: 'right', format: (_v, row) => fmtMoney(row.fee) },
  ...interestColumns,
  {
    key: 'playingTimeHappiness',
    label: 'Playing time',
    width: 170,
    sortValue: (row) => playingTimeScore(row.playingTimeHappiness),
    format: (_v, row) => fmtPlayingTime(row.playingTimeHappiness, row.playingTimeHappinessStatus),
  },
  { key: 'status', label: 'Status', width: 110, format: (_v, row) => statusFlags(row).join(', ') || '–' },
  { key: 'clubRep', label: 'Club Rep', width: 85, align: 'right', defHidden: true },
  { key: 'worldRep', label: 'World Rep', width: 85, align: 'right', defHidden: true },
  { key: 'height', label: 'Height', width: 70, align: 'right', defHidden: true, format: (v) => (v ? v + ' cm' : '–') },
  { key: 'foot', label: 'Foot', width: 75, defHidden: true, format: (_v, row) => footLabel(row) },
  ...(displayAllMeta.value ? allMetaColumns : []),
]);

const rows = computed<any[]>((previous) => state.mode === 'shortlist' ? state.filtered : previous ?? []);
const selectedIds = ref<Set<number>>(new Set());
const remote = remoteTableEnabled();
const remoteRequest = computed(() => remoteRowsRequest('shortlist'));
const remoteKey = computed(() => remoteRowsKey('shortlist'));
const shortlistName = ref('LazyFM27');
const notice = ref('');
const loadingGameShortlist = ref(false);
const fileAction = ref<'import' | 'export' | null>(null);
const wailsHost = window.api?.host === 'wails';
let noticeTimer = 0;

function flash(message: string) {
  notice.value = message;
  window.clearTimeout(noticeTimer);
  noticeTimer = window.setTimeout(() => (notice.value = ''), 3500);
}

function exportIds(): number[] {
  return selectedIds.value.size ? [...selectedIds.value] : [...state.shortlist];
}

async function exportFmf(ids?: number[]) {
  if (fileAction.value) return;
  const targets = ids ?? exportIds();
  if (!targets.length) return flash('No players to export.');
  const name = shortlistName.value.trim() || 'LazyFM27';
  fileAction.value = 'export';
  try {
      await window.api.exportFmf(name, targets);
    flash(`Exported ${targets.length} player(s) to ${name}.fmf.`);
  } catch (error) {
    flash(`Export failed: ${String(error)}`);
  } finally {
    fileAction.value = null;
  }
}

async function importFmf() {
  if (fileAction.value) return;
  fileAction.value = 'import';
  try {
    const result = await window.api.importFmf();
    if (!result) return;
    result.ids.forEach((id) => state.shortlist.add(id));
    saveShortlist();
    flash(`Imported ${result.ids.length} player(s) from ${result.name}.`);
  } catch (error) {
    flash(`Import failed: ${String(error)}`);
  } finally {
    fileAction.value = null;
  }
}

async function loadFromGame() {
  if (loadingGameShortlist.value) return;
  if (!window.confirm('Is Scouting > Shortlist open in FM? Other player searches can look identical. Keep the shortlist open until loading finishes.')) return;
  loadingGameShortlist.value = true;
  try {
    const count = await loadGameShortlist();
    flash(`Loaded ${count} player(s) from the game shortlist.`);
  } catch (error) {
    flash(`Game shortlist load failed: ${String(error)}`);
  } finally {
    loadingGameShortlist.value = false;
  }
}

function removeSelected() {
  if (!selectedIds.value.size) return flash('Select players first.');
  selectedIds.value.forEach((id) => state.shortlist.delete(id));
  saveShortlist();
  selectedIds.value = new Set();
  state.selected = null;
  flash('Removed selected players from the shortlist.');
}

function clearAll(): void {
  if (!state.shortlist.size) return;
  if (!window.confirm(`Remove all ${state.shortlist.size} players from the shortlist?`)) return;
  state.shortlist.clear();
  state.selected = null;
  selectedIds.value = new Set();
  saveShortlist();
  flash('Shortlist cleared.');
}

onUnmounted(() => window.clearTimeout(noticeTimer));
</script>

<template>
  <section class="flex h-full min-h-0 flex-col gap-2">
    <div class="flex flex-wrap items-center gap-2 rounded-md border border-slate-700 bg-slate-900 p-2 text-xs">
      <UiInput v-model="shortlistName" class="w-40" aria-label="Shortlist name" placeholder="Shortlist name" />
      <GetInterest :selected-ids="selectedIds" />
      <UiButton class="hover:bg-white/5" :loading="fileAction === 'export'" :disabled="!selectedIds.size || !!fileAction || loadingGameShortlist" @click="exportFmf()">Export selected</UiButton>
      <UiButton class="hover:bg-white/5" :loading="fileAction === 'export'" :disabled="!state.shortlist.size || !!fileAction || loadingGameShortlist" @click="exportFmf([...state.shortlist])">Export all</UiButton>
      <UiButton title="FMF compatibility is unverified. Back up your shortlist before importing or exporting." class="hover:bg-white/5" :loading="fileAction === 'import'" :disabled="!!fileAction || loadingGameShortlist" @click="importFmf">Import .fmf</UiButton>
      <UiButton v-if="wailsHost" class="hover:bg-white/5" :loading="loadingGameShortlist" :disabled="!!fileAction" @click="loadFromGame">
        {{ loadingGameShortlist ? 'Loading game shortlist…' : 'Load from game' }}
      </UiButton>
      <UiButton class="border-rose-400/50 text-rose-300 hover:bg-rose-400/10" :disabled="!selectedIds.size" @click="removeSelected">Remove selected</UiButton>
      <UiButton class="border-rose-400/50 text-rose-300 hover:bg-rose-400/10" :disabled="!state.shortlist.size" @click="clearAll">Clear all</UiButton>
      <UiButton class="hover:bg-white/5" :disabled="!selectedIds.size" @click="selectedIds = new Set(); state.selected = null">Clear selection</UiButton>
      <span v-if="notice" class="ml-auto text-emerald-300">{{ notice }}</span>
      <span v-else class="ml-auto text-slate-400">{{ state.shortlist.size }} shortlisted</span>
      <PreviewToggle />
    </div>
    <div class="flex min-h-0 flex-1 gap-3">
      <div class="flex w-64 shrink-0 flex-col gap-2">
        <FilterSidebar mode="shortlist" class="min-h-0 flex-1" />
      </div>
      <div class="flex min-h-0 min-w-0 flex-1 gap-3">
        <div class="flex min-h-0 min-w-0 flex-1 flex-col gap-2">
          <FilterChips />
          <RemoteRowsTable
            v-if="remote"
            :columns="columns"
            :request="remoteRequest"
            :query-key="remoteKey"
            total-key="shortlist"
            storage-key="shortlist"
            population="players"
            empty-text="No shortlisted players match these filters."
            selectable
            :selected-ids="selectedIds"
            @update:selected-ids="selectedIds = $event"
          />
          <template v-else>
            <EmptyState v-if="!rows.length" message="No shortlisted players match these filters." />
            <DataTable
              v-else
              :columns="columns"
              :rows="rows"
              storage-key="shortlist"
              population="players"
              selectable
              :selected-ids="selectedIds"
              @update:selected-ids="selectedIds = $event"
            />
          </template>
        </div>
        <PlayerPreview v-if="state.mode === 'shortlist' && previewOpen && state.selected" :player="state.selected" @close="previewOpen = false" />
      </div>
    </div>
  </section>
</template>

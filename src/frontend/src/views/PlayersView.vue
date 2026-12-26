<script setup lang="ts">
import UiCheckbox from '../components/ui/UiCheckbox.vue';
import GetInterest from '../components/GetInterest.vue';
import UiIcon from '../components/ui/UiIcon.vue';
import { computed, ref, shallowRef, watch } from 'vue';
import { state, applyFilters, saveShortlist, remoteTableEnabled, remoteRowsRequest, remoteRowsKey } from '../stores/state';
import DataTable from '../components/DataTable.vue';
import RemoteRowsTable from '../components/RemoteRowsTable.vue';
import type { Column } from '../components/DataTable.vue';
import FilterSidebar from '../components/FilterSidebar.vue';
import { interestColumns } from '../lib/interestTrial';
import FilterChips from '../components/FilterChips.vue';
import BulkBar from '../components/BulkBar.vue';
import PlayerPreview from '../components/PlayerPreview.vue';
import PreviewToggle from '../components/PreviewToggle.vue';
import { displayAllMeta, previewOpen } from '../lib/playerPreview';
import { allMetaColumns, metaPositionColumn } from '../lib/metaColumns';
import EmptyState from '../components/EmptyState.vue';
import { fmtMoney, fmtWage, fmtDate } from '../lib/format';
import { fmtPlayingTime, playingTimeScore } from '../lib/playing-time';
import { POS_ORDER, XI_FORMATIONS, isValidFormation, type Player } from '../lib/bestxi';
import { myClubPlayers } from '../lib/my-player';
import { squadLineupPositions } from '../lib/squad-lineups';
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

const props = withDefaults(defineProps<{ mode?: 'players' | 'myplayer' }>(), { mode: 'players' });
const highlightLineups = ref(true);
const remote = remoteTableEnabled();
const remoteMyPlayers = shallowRef<any[]>([]);
if (remote && props.mode === 'myplayer') {
  watch(
    () => [state.dataReady, state.dumpStamp] as const,
    async ([ready]) => {
      if (!ready || !window.api?.clubPlayers) return;
      try {
        const rows = await window.api.clubPlayers();
        if (Array.isArray(rows)) remoteMyPlayers.value = rows;
      } catch {
        remoteMyPlayers.value = [];
      }
    },
    { immediate: true },
  );
}

const firstTeamLineups = computed(() => {
  const primary = new Map<string, string>();
  const backup = new Map<string, string>();
  const ids = new Set<string>();
  if (props.mode !== 'myplayer') return { primary, backup, ids };
  const custom = state.xiCustomFormations[state.bestXiFormation];
  const formation = isValidFormation(custom) ? custom
    : XI_FORMATIONS[state.bestXiFormation] || XI_FORMATIONS['4-3-3 DM Wide'];
  const threshold = Math.max(1, Math.min(20, Number(state.anProfThreshold) || 15));
  const genders = state.genderPreference === 'both' ? [0, 1]
    : [state.genderPreference === 'women' ? 1 : 0];
  for (const gender of genders) {
    const source = remote && props.mode === 'myplayer' ? remoteMyPlayers.value : (state.players || []);
    const players = myClubPlayers(source, state.meta, ['first'], gender);
    for (const player of players) ids.add(String(player.id));
    const lineups = squadLineupPositions(players, formation, threshold);
    for (const [id, pos] of lineups.primary) primary.set(id, pos);
    for (const [id, pos] of lineups.backup) backup.set(id, pos);
  }
  return { primary, backup, ids };
});

function lineupRowColor(player: Player): string {
  const id = String(player.id);
  const { primary, backup, ids } = firstTeamLineups.value;
  if (!ids.has(id)) return '';
  if (primary.has(id)) return '#123d35';
  if (backup.has(id)) return '#403b20';
   return '';
}

const columns = computed<Column[]>(() => {
  const lineups = firstTeamLineups.value;
  const position = (row: Player) => lineups.primary.get(String(row.id)) || lineups.backup.get(String(row.id)) || '–';
  return [
  { key: 'sl', label: 'Shortlist', width: 34, star: true },
  { key: 'name', label: 'Name', width: 180, sticky: true },
  { key: 'age', label: 'Age', width: 50, align: 'right', format: (_v, row) => String(getAge(row) ?? '–') },
  { key: 'pos', label: 'Position', width: 95, format: (_v, row) => positionLabel(row) },
  ...(props.mode === 'myplayer' ? [{
    key: 'bestXi', label: 'Best XI', width: 85,
    sortValue: (row: Player) => {
      const index = POS_ORDER.indexOf(position(row) as typeof POS_ORDER[number]);
      return index < 0 ? null : index;
    },
    format: (_v: unknown, row: Player) => position(row),
  }] : []),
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
  ...(props.mode === 'myplayer' ? [{
    key: 'playingTimeHappiness',
    label: 'Playing time',
    width: 170,
    sortValue: (row: any) => playingTimeScore(row.playingTimeHappiness),
    format: (_v: unknown, row: any) =>
      fmtPlayingTime(row.playingTimeHappiness, row.playingTimeHappinessStatus),
  }] : []),
  { key: 'expires', label: 'Expires', width: 110, format: (_v, row) => fmtDate(row.expires) },
  { key: 'wage', label: 'Wage', width: 100, align: 'right', format: (_v, row) => fmtWage(row.wage) },
  { key: 'valueBefore', label: 'Value before', width: 115, align: 'right', defHidden: true, format: (_v, row) => fmtMoney(valueBefore(row)) },
  { key: 'value', label: 'Value', width: 155, align: 'right', format: (_v, row) => fmtMoney(row.value) },
  { key: 'minimumFeeReleaseClause', label: 'Min. Release Fee', width: 140, align: 'right', format: (_v, row) => fmtMoney(row.minimumFeeReleaseClause) },
  { key: 'fee', label: 'Asking price', width: 175, align: 'right', format: (_v, row) => fmtMoney(row.fee) },
  ...interestColumns,
  { key: 'status', label: 'Status', width: 110, format: (_v, row) => statusFlags(row).join(', ') || '–' },
  { key: 'clubRep', label: 'Club Rep', width: 85, align: 'right', defHidden: true },
  { key: 'worldRep', label: 'World Rep', width: 85, align: 'right', defHidden: true },
  { key: 'height', label: 'Height', width: 70, align: 'right', defHidden: true, format: (v) => (v ? v + ' cm' : '–') },
  { key: 'foot', label: 'Foot', width: 75, defHidden: true, format: (_v, row) => footLabel(row) },
  ...(displayAllMeta.value ? allMetaColumns : []),
  ];
});

const rows = computed<any[]>((previous) => state.mode === props.mode ? state.filtered : previous ?? []);
const selectedIds = ref<Set<number>>(new Set());
const bestXiSortRanks = computed(() => {
  const ranks: Record<string, number> = {};
  if (props.mode !== 'myplayer') return ranks;
  const { primary, backup } = firstTeamLineups.value;
  for (const [id, pos] of primary) {
    const index = POS_ORDER.indexOf(pos as typeof POS_ORDER[number]);
    if (index >= 0) ranks[id] = index;
  }
  for (const [id, pos] of backup) {
    if (primary.has(id)) continue;
    const index = POS_ORDER.indexOf(pos as typeof POS_ORDER[number]);
    if (index >= 0) ranks[id] = index;
  }
  return ranks;
});

const remoteRequest = computed(() => {
  const request = remoteRowsRequest(props.mode);
  if (props.mode === 'myplayer') request.bestXiSortRanks = bestXiSortRanks.value;
  return request;
});
const remoteKey = computed(() => {
  const base = remoteRowsKey(props.mode);
  return props.mode === 'myplayer' ? `${base}:${JSON.stringify(bestXiSortRanks.value)}` : base;
});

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
</script>

<template>
  <section class="flex h-full min-h-0 gap-3">
    <div class="flex w-64 shrink-0 flex-col gap-2">
      <FilterSidebar :mode="mode" class="min-h-0 flex-1" />
    </div>
    <div class="flex min-h-0 min-w-0 flex-1 flex-col gap-2">
      <div v-if="state.mode === 'myplayer'" class="flex flex-wrap items-center gap-3 rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-300">
        <span class="font-semibold uppercase tracking-wide text-slate-500">My player teams</span>
        <label v-for="team in [{ key: 'first', label: 'First team' }, { key: 'res', label: 'Reserves' }, { key: 'youth', label: 'Youth' }]" :key="team.key" class="flex cursor-pointer items-center gap-1.5">
           <UiCheckbox v-model="state.myPlayerTeamFilter" :value="team.key" :aria-label="team.label" @change="applyFilters" />
          {{ team.label }}
        </label>
        <label class="ml-auto flex cursor-pointer items-center gap-1.5">
          <UiCheckbox v-model="highlightLineups" aria-label="Highlight Best XI" />
          Highlight Best XI
        </label>
      </div>
      <FilterChips />
      <p v-if="mode === 'myplayer'" class="text-xs text-slate-400">
        First team only:
        <span class="rounded bg-emerald-500/20 px-2 text-emerald-300">Best XI</span>
        <span class="ml-2 rounded bg-yellow-400/20 px-2 text-yellow-300">Backup XI</span>
        · {{ state.bestXiFormation }} · Meta · Includes unavailable players
      </p>
      <BulkBar :count="selectedIds.size" mode="players" @add="addSelectedToShortlist" @clear="clearSelection">
        <template #default><GetInterest v-if="mode === 'players'" :selected-ids="selectedIds" /></template>
        <template #actions><PreviewToggle /></template>
      </BulkBar>
      <RemoteRowsTable
        v-if="remote"
        :columns="columns"
        :request="remoteRequest"
        :query-key="remoteKey"
        :row-color="mode === 'myplayer' && highlightLineups ? lineupRowColor : undefined"
        :total-key="mode"
        storage-key="players"
        population="players"
        empty-text="No players match these filters. Try clearing the search."
        selectable
        :selected-ids="selectedIds"
        @update:selected-ids="selectedIds = $event"
      />
      <template v-else>
        <EmptyState v-if="!rows.length" message="No players match these filters. Try clearing the search." />
        <DataTable
          v-else
          :columns="columns"
          :rows="rows"
          :row-color="mode === 'myplayer' && highlightLineups ? lineupRowColor : undefined"
          storage-key="players"
          population="players"
          selectable
          :selected-ids="selectedIds"
          @update:selected-ids="selectedIds = $event"
        />
      </template>
    </div>
    <PlayerPreview v-if="state.mode === mode && previewOpen && state.selected" :player="state.selected" @close="previewOpen = false" />
  </section>
</template>

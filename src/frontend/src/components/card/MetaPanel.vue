<script setup lang="ts">
import { computed } from 'vue';
import { Tooltip } from '@vase-ui/vue/tooltip';
import { applyFilters, state } from '../../stores/state';
import { metaScoreWithSynergy, synergyBonus } from '../../lib/presets';
import { META_POSITIONS, metaPaScore, metaScoresByPosition, normalizeMetaPosition } from '../../lib/models';
import { metricValueColorClass } from '../../lib/rankings';
import TanStackTable from '../TanStackTable.vue';
import type { TanStackTableColumn } from '../TanStackTable.vue';
import UiIcon from '../ui/UiIcon.vue';
import UiSelect from '../ui/UiSelect.vue';

const props = withDefaults(defineProps<{ player: any; compact?: boolean }>(), { compact: false });

const items: Record<string, string> = {
  best: 'Highest proficiency',
  ...Object.fromEntries(META_POSITIONS.map((p) => [p, p])),
};
const positionOptions = Object.entries(items).map(([value, label]) => ({ value, label }));

const viewPos = computed({
  get: () => state.metaViewPos || 'best',
  set: (v: string) => {
    state.filters.syncMetaFromPosition = false;
    state.metaViewPos = v === 'best' ? null : normalizeMetaPosition(v);
    try { localStorage.setItem('fm27ms_metaviewpos', state.metaViewPos || ''); } catch { /* storage unavailable */ }
    // Scores already have separate caches per position; changing the view does
    // not require touching every player.
    if (['players', 'myplayer', 'shortlist', 'staff'].includes(state.mode)) applyFilters();
  },
});

const score = computed(() => metaScoreWithSynergy(props.player));
const bonus = computed(() => synergyBonus(props.player));
const attackOrder = ['ST', 'AML', 'AMC', 'AMR', 'ML', 'MC', 'MR', 'DM', 'WBL', 'WBR', 'DL', 'DC', 'DR', 'GK'];
const positionScores = computed(() => {
  const player = props.player;
  // The compact panel only needs the effective scores already in the snapshot.
  const scores = player?._domain?.metaByPosition;
  const rows = props.compact && scores
    ? Object.keys(scores).map(pos => ({
        pos, prof: player.posProficiency?.[pos] ?? null, effectiveMeta: scores[pos],
      }))
    : [...metaScoresByPosition(player, player?.attrs ?? null)];
  return rows.sort((a, b) => (b.prof ?? 0) - (a.prof ?? 0) || attackOrder.indexOf(a.pos) - attackOrder.indexOf(b.pos));
});
const compactPositionColumns = computed(() => {
  const split = Math.ceil(positionScores.value.length / 2);
  return [
    positionScores.value.slice(0, split),
    positionScores.value.slice(split),
  ].filter((column) => column.length);
});
const paScore = computed(() => (state.hideCapa ? null : metaPaScore(props.player)));
const fmt = (v: number | null) => (v == null ? '–' : (v >= 0 ? '+' : '') + v.toFixed(2));

const tableColumns: TanStackTableColumn<any>[] = [
  { key: 'pos', label: 'Pos', width: 70 },
  {
    key: 'prof',
    label: 'Prof',
    width: 60,
    align: 'right',
    format: (value) => String(value ?? '–'),
    cellClass: (value) => value == null ? 'text-slate-500' : 'text-slate-300',
  },
  {
    key: 'effectiveMeta',
     label: 'Effective meta',
    width: 70,
    align: 'right',
    format: (value) => fmt(value as number | null),
    cellClass: (value, row) => metricValueColorClass(
      'meta',
      value == null ? null : Number(value),
      'players',
      row?.pos,
    ),
  },
];
</script>

<template>
   <section class="min-w-0" :class="compact ? 'mt-0' : 'mt-1'">
    <div v-if="!compact" class="flex items-center justify-between gap-2">
      <div class="flex items-center gap-1.5">
        <h3 class="text-xs font-bold uppercase tracking-wider text-slate-400">Meta score</h3>
        <Tooltip.Provider>
          <Tooltip.Root>
            <Tooltip.Trigger class="rounded-full border border-slate-600 px-1.5 text-xs text-slate-400 hover:text-slate-200">
              <UiIcon name="info-circle" />
            </Tooltip.Trigger>
            <Tooltip.Portal>
              <Tooltip.Positioner :side-offset="6">
                <Tooltip.Popup class="z-50 max-w-[240px] rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs leading-relaxed text-slate-300 shadow-xl">
                  Points above an all-8 baseline for the selected position, including proficiency and any synergy bonus from the active preset.
                </Tooltip.Popup>
              </Tooltip.Positioner>
            </Tooltip.Portal>
          </Tooltip.Root>
        </Tooltip.Provider>
      </div>
      <UiSelect v-model="viewPos" :options="positionOptions" aria-label="Meta position" />
    </div>

    <div v-if="!compact" class="mt-2 flex items-baseline gap-3">
       <span
         class="text-2xl font-bold tabular-nums"
         :class="metricValueColorClass('meta', score)"
       >{{ fmt(score) }}</span>
      <span v-if="bonus > 0" class="text-xs text-sky-300">+{{ bonus.toFixed(2) }} synergy</span>
    </div>

    <div v-if="!compact && paScore != null" class="mt-2 text-xs">
      <span class="text-slate-400" title="Meta calculated from projected attributes using the formula selected in Settings">PA Meta</span>
       <span class="ml-2 tabular-nums" :class="metricValueColorClass('metapa', paScore)">{{ fmt(paScore) }}</span>
    </div>

      <div v-if="positionScores.length && compact" class="grid min-w-0 grid-cols-2 gap-1.5">
        <div
          v-for="(rows, columnIndex) in compactPositionColumns"
          :key="columnIndex"
          class="min-w-0 overflow-hidden rounded-md border border-slate-700/80 bg-slate-900/70"
          :class="compactPositionColumns.length === 1 ? 'col-span-2' : ''"
        >
          <div class="grid grid-cols-[2rem_2rem_minmax(0,1fr)] gap-x-1 bg-slate-800 px-2 py-2 text-[10px] font-semibold uppercase tracking-wide text-slate-400">
            <span>Pos</span>
            <span class="text-right" title="Proficiency">Prof</span>
            <span class="text-right" title="Effective meta">Eff Meta</span>
          </div>
          <div
            v-for="(row, index) in rows"
            :key="row.pos"
            class="grid grid-cols-[2rem_2rem_minmax(0,1fr)] items-center gap-x-1 px-2 py-2 text-xs tabular-nums"
            :class="index % 2 ? 'bg-slate-800/40' : ''"
          >
            <span class="min-w-0 truncate font-medium text-slate-300">{{ row.pos }}</span>
            <span class="text-right text-slate-400">{{ row.prof ?? '–' }}</span>
            <span class="text-right" :class="metricValueColorClass('meta', row.effectiveMeta, 'players', row.pos)">{{ fmt(row.effectiveMeta) }}</span>
          </div>
        </div>
      </div>
      <div v-else-if="positionScores.length" class="min-w-0 overflow-x-auto">
        <TanStackTable :rows="positionScores" :columns="tableColumns" empty-text="" />
      </div>
  </section>
</template>

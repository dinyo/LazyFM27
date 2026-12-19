<script lang="ts">
import type { Player } from '../../lib/bestxi';

export interface CompareColumn {
  key: string;
  label: string;
  get: (player: Player, pos: string) => unknown;
  format?: (value: unknown, player: Player, pos: string) => string;
  cellClass?: (value: unknown, player: Player, pos: string) => string;
  align?: 'left' | 'right';
  width?: number;
  defaultHidden?: boolean;
}
</script>

<script setup lang="ts">
import ClubName from '../ClubName.vue';
import { computed } from 'vue';
import {
  createSortedRowModel,
  rowSortingFeature,
  tableFeatures as createTableFeatures,
  useTable,
  type ColumnDef,
  type SortingState,
} from '@tanstack/vue-table';
import { metricText, type Metric } from '../../lib/analysis';
import { metricValueColorClass, type RankedMetric } from '../../lib/rankings';
import UiIcon from '../ui/UiIcon.vue';

const props = withDefaults(defineProps<{
  players: Player[];
  pos: string;
  metrics?: Metric[];
  columns?: CompareColumn[];
  title?: string;
  sortKey?: string;
  sortDir?: number;
  externalOrder?: boolean;
  limit?: number;
  widths?: Record<string, number>;
}>(), {
  metrics: () => [],
  columns: () => [],
  title: '',
  sortKey: 'meta',
  sortDir: -1,
  externalOrder: false,
  limit: 5,
  widths: () => ({}),
});

const emit = defineEmits<{
  sort: [key: string];
  select: [player: Player];
  resize: [key: string, width: number];
  reorder: [from: string, to: string];
}>();
let dragColumn = '';

const columns = computed<CompareColumn[]>(() => [
  ...(props.columns.length ? props.columns : [
    { key: 'name', label: 'Name', get: (player: Player) => player.name || '', width: 150 },
    ...props.metrics.map((metric) => ({
      key: metric.key,
      label: metric.label,
      get: metric.get,
      format: (value: unknown) => metricText(metric.key, typeof value === 'number' ? value : null, false),
      cellClass: (value: unknown) =>
        metricValueColorClass(
          metric.key as RankedMetric,
          typeof value === 'number' ? value : null,
          'players',
          props.pos,
        ),
      align: 'right' as const,
      width: 74,
    })),
  ]),
]);

const collator = new Intl.Collator('en', { numeric: true });
const tableFeatureConfig = createTableFeatures({ rowSortingFeature, sortedRowModel: createSortedRowModel() });

function valueOf(column: CompareColumn, player: Player): unknown {
  try {
    return column.get(player, props.pos);
  } catch {
    return null;
  }
}

function compareValues(a: unknown, b: unknown): number {
  if (a == null || a === '') return b == null || b === '' ? 0 : 1;
  if (b == null || b === '') return -1;
  if (typeof a === 'number' && typeof b === 'number') return a - b;
  const an = Number(a);
  const bn = Number(b);
  if (Number.isFinite(an) && Number.isFinite(bn)) return an - bn;
  return collator.compare(String(a), String(b));
}

const sorting = computed<SortingState>(() =>
  !props.externalOrder && props.sortKey ? [{ id: props.sortKey, desc: props.sortDir < 0 }] : [],
);

const columnDefs = computed<ColumnDef<typeof tableFeatureConfig, Player>[]>(() =>
  columns.value.map((column) => ({
    id: column.key,
    accessorFn: (player: Player) => valueOf(column, player),
    sortFn: (rowA, rowB, id) => compareValues(rowA.getValue(id), rowB.getValue(id)),
    header: column.label,
  })),
);

const table = useTable<typeof tableFeatureConfig, Player>({
  features: tableFeatureConfig,
  data: computed(() => props.players),
  columns: columnDefs,
  state: computed(() => ({ sorting: sorting.value })),
});

const rows = computed(() =>
  table.getRowModel().rows
    .slice(0, Math.max(0, props.limit))
    .map((row) => row.original),
);
const totalWidth = computed(() =>
  columns.value.reduce((total, column) => total + (props.widths[column.key] || column.width || 74), 0),
);

function arrow(key: string): string {
  return key === props.sortKey ? (props.sortDir < 0 ? 'down' : 'up') : '';
}

function startResize(event: MouseEvent, key: string): void {
  event.preventDefault();
  event.stopPropagation();
  const startX = event.clientX;
  const column = columns.value.find((item) => item.key === key);
  const startWidth = props.widths[key] || column?.width || (key === 'name' ? 150 : 74);
  const move = (e: MouseEvent) => emit('resize', key, Math.max(40, Math.round(startWidth + e.clientX - startX)));
  const up = () => {
    document.removeEventListener('mousemove', move);
    document.removeEventListener('mouseup', up);
  };
  document.addEventListener('mousemove', move);
  document.addEventListener('mouseup', up);
}

function columnStyle(column: CompareColumn): Record<string, string> | undefined {
  const width = props.widths[column.key] || column.width;
  return width ? { width: `${width}px` } : undefined;
}

function cellText(column: CompareColumn, player: Player): string {
  const value = valueOf(column, player);
  if (column.format) return column.format(value, player, props.pos);
  if (value == null || value === '') return '–';
  if (typeof value === 'boolean') return value ? 'Yes' : '–';
  return String(value);
}

function dropColumn(key: string): void {
  if (dragColumn && key !== 'name' && dragColumn !== 'name') emit('reorder', dragColumn, key);
  dragColumn = '';
}
</script>

<template>
  <div class="min-w-0 rounded-lg border border-slate-700 bg-slate-950/60">
    <div v-if="title" class="border-b border-slate-700 px-3 py-2 text-xs font-semibold text-slate-200">{{ title }}</div>
    <div class="overflow-x-auto">
      <table class="w-full text-xs" :style="{ minWidth: `${totalWidth}px` }">
        <thead class="bg-slate-800">
          <tr class="text-xs uppercase tracking-wide text-slate-400">
            <th v-for="column in columns" :key="column.key"
                :draggable="column.key !== 'name'"
                 class="group relative cursor-pointer whitespace-nowrap px-2 py-1.5 text-left font-medium hover:text-emerald-300"
                :class="column.align === 'right' ? 'text-right' : ''"
                :style="columnStyle(column)"
                @click="emit('sort', column.key)"
                @dragstart="dragColumn = column.key"
                @dragover.prevent
                @drop.prevent="dropColumn(column.key)"
                @dragend="dragColumn = ''">
               {{ column.label }}
               <UiIcon v-if="arrow(column.key)" :name="`chevron-${arrow(column.key)}`" size="0.8em" class="ml-1 inline-block" />
               <span class="absolute right-0 top-0 h-full w-1 cursor-col-resize opacity-0 hover:bg-emerald-400/50 group-hover:opacity-100"
                    title="Drag to resize" @mousedown="startResize($event, column.key)" @click.stop />
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="player in rows" :key="player.id"
              class="cursor-pointer border-t border-slate-700/60 hover:bg-white/5" @click="emit('select', player)">
            <td v-for="column in columns" :key="column.key"
                 class="max-w-xs truncate px-2 py-1 text-slate-300"
                 :class="[
                   column.align === 'right' ? 'text-right tabular-nums' : '',
                   column.cellClass?.(valueOf(column, player), player, props.pos),
                 ]"
                 :style="columnStyle(column)">
               <ClubName v-if="column.key === 'club'" :player="player" />
               <template v-else>{{ cellText(column, player) }}</template>
            </td>
          </tr>
          <tr v-if="!rows.length">
            <td :colspan="columns.length" class="px-2 py-4 text-center text-slate-400">–</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>

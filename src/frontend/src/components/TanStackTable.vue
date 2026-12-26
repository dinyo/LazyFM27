<script lang="ts">
export interface TanStackTableColumn<T = Record<string, unknown>> {
  key: string;
  label: string;
  value?: (row: T) => unknown;
  format?: (value: unknown, row: T) => string;
  cellClass?: (value: unknown, row: T) => string;
  align?: 'left' | 'right';
  width?: number;
}
</script>

<script setup lang="ts" generic="T extends Record<string, any>">
import { computed, ref } from 'vue';
import UiIcon from './ui/UiIcon.vue';
import { sortByRules, useMultiSort } from '../lib/multi-sort';

const props = withDefaults(
  defineProps<{
    columns: TanStackTableColumn<T>[];
    rows: T[];
    sortKey?: string;
    sortDir?: 1 | -1;
    emptyText?: string;
    rowKey?: (row: T, index: number) => string | number;
  }>(),
  {
    sortKey: '',
    sortDir: 1,
    emptyText: 'No rows to show.',
    rowKey: undefined,
  },
);

const emit = defineEmits<{
  sort: [key: string];
  rowClick: [row: T];
}>();

function valueOf(column: TanStackTableColumn<T>, row: T): unknown {
  try {
    return column.value ? column.value(row) : row[column.key];
  } catch {
    return null;
  }
}

function textOf(column: TanStackTableColumn<T>, row: T): string {
  const value = valueOf(column, row);
  if (column.format) return column.format(value, row);
  if (value == null || value === '') return '–';
  if (typeof value === 'boolean') return value ? 'Yes' : 'No';
  return String(value);
}

const multiSort = useMultiSort(() => ({ key: props.sortKey, dir: props.sortDir }));
const columnsByKey = computed(() => new Map(props.columns.map(column => [column.key, column])));
const tableRows = computed(() => sortByRules(props.rows, multiSort.rules.value, (row, key) => {
  const column = columnsByKey.value.get(key);
  return column ? valueOf(column, row) : null;
}).map(original => ({ original })));
function priority(key: string): number {
  return multiSort.rules.value.findIndex(rule => rule.key === key) + 1;
}
function direction(key: string): number {
  return multiSort.rules.value.find(rule => rule.key === key)?.dir ?? 1;
}
const tableWidth = computed(() => props.columns.reduce((total, column) => total + (column.width ?? 120), 0));
const activeColumn = ref('');

function rowKey(row: T, index: number): string | number {
  return props.rowKey?.(row, index) ?? index;
}

function clickHeader(column: TanStackTableColumn<T>, event: MouseEvent | KeyboardEvent): void {
  activeColumn.value = column.key;
  let sample: unknown;
  for (const row of props.rows) {
    sample = valueOf(column, row);
    if (sample != null) break;
  }
  multiSort.toggle(column.key, event.shiftKey, typeof sample === 'number');
  if (!event.shiftKey) emit('sort', column.key);
}
</script>

<template>
  <div class="min-w-0 overflow-auto rounded-lg border border-slate-700 bg-slate-900/75 text-xs" role="table" :aria-rowcount="rows.length">
    <div class="sticky top-0 z-10 flex min-w-max bg-slate-800 text-xs text-slate-400" role="row">
      <div
        v-for="column in columns"
        :key="column.key"
        role="columnheader"
        class="flex flex-none cursor-pointer items-center gap-1 overflow-hidden px-2 py-1.5 font-medium outline-none hover:text-emerald-300 focus-visible:text-emerald-300"
        :class="[column.align === 'right' ? 'justify-end text-right' : '', activeColumn === column.key ? 'text-emerald-300' : '']"
        :style="{ width: `${column.width ?? 120}px` }"
        tabindex="0"
        @click="clickHeader(column, $event)"
        @keydown.enter="clickHeader(column, $event)"
        @keydown.space.prevent="clickHeader(column, $event)"
      >
        <span>{{ column.label }}</span>
        <UiIcon
          v-if="priority(column.key)"
          :name="direction(column.key) < 0 ? 'chevron-down' : 'chevron-up'"
          size="0.8em"
        />
        <sup v-if="multiSort.rules.value.length > 1 && priority(column.key)" class="text-[9px] text-emerald-300">{{ priority(column.key) }}</sup>
      </div>
    </div>

    <div v-if="tableRows.length">
      <div
        v-for="(tableRow, index) in tableRows"
        :key="rowKey(tableRow.original, index)"
        class="flex min-w-max cursor-pointer border-t border-slate-700/70 text-slate-200 hover:bg-white/5"
        role="row"
        @click="emit('rowClick', tableRow.original)"
      >
        <div
          v-for="column in columns"
          :key="column.key"
          role="cell"
          class="flex-none overflow-hidden text-ellipsis whitespace-nowrap px-2 py-1.5"
          :class="[column.align === 'right' ? 'text-right tabular-nums' : '', column.cellClass?.(valueOf(column, tableRow.original), tableRow.original)]"
          :style="{ width: `${column.width ?? 120}px` }"
        >
          {{ textOf(column, tableRow.original) }}
        </div>
      </div>
    </div>
    <div v-else class="p-5 text-center text-slate-400">{{ emptyText }}</div>
  </div>
</template>

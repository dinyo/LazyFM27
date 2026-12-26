<script setup lang="ts">
import { nextTick, ref, shallowRef, watch } from 'vue';
import DataTable from './DataTable.vue';
import type { Column } from './DataTable.vue';
import { state } from '../stores/state';

const props = withDefaults(defineProps<{
  columns: Column[];
  request: Record<string, any>;
  queryKey: string;
  storageKey: string;
  population?: 'players' | 'staff';
  selectable?: boolean;
  selectedIds?: Set<number>;
  rowColor?: (row: any) => string;
  emptyText?: string;
  totalKey?: string;
}>(), {
  population: 'players',
  selectable: false,
  selectedIds: () => new Set<number>(),
  rowColor: undefined,
  emptyText: 'No matching rows.',
  totalKey: '',
});

const CHUNK = 256;
const MAX_CHUNKS = 48;
const PLACEHOLDER = Object.freeze({ __placeholder: true });

const total = ref(0);
const rows = shallowRef<any[]>([]);
const loadedChunks = new Map<number, number[]>();
const pendingChunks = new Map<number, Promise<void>>();
let revision = 0;
const queryEpoch = ref(0);

function rebuildRows() {
  const next = new Array(total.value).fill(PLACEHOLDER);
  for (const [chunkIndex, chunkRows] of loadedChunks) {
    const start = chunkIndex * CHUNK;
    for (let i = 0; i < chunkRows.length; i++) next[start + i] = chunkRows[i];
  }
  rows.value = next;
}

function trimCache(centerChunk: number) {
  if (loadedChunks.size <= MAX_CHUNKS) return;
  const keys = [...loadedChunks.keys()].sort((a, b) => Math.abs(a - centerChunk) - Math.abs(b - centerChunk));
  while (keys.length > MAX_CHUNKS) {
    const removed = keys.pop();
    if (removed !== undefined) loadedChunks.delete(removed);
  }
}

function fetchChunk(chunkIndex: number, token: number): Promise<void> {
  const existing = pendingChunks.get(chunkIndex);
  if (existing) return existing;
  const start = chunkIndex * CHUNK;
  const promise = (async () => {
    if (!window.api?.queryRows) return;
    try {
      const response = await window.api.queryRows({
        ...props.request,
        offset: start,
        limit: CHUNK,
      });
      if (token !== revision) return;
      const nextTotal = Number(response?.total) || 0;
      const chunk = Array.isArray(response?.rows) ? response.rows : [];
      if (nextTotal !== total.value) {
        total.value = nextTotal;
      }
      state.remoteTotals[props.totalKey || props.storageKey] = nextTotal;
      loadedChunks.set(chunkIndex, chunk);
      trimCache(Math.floor(start / CHUNK));
      rebuildRows();
    } catch {
      // Leave placeholders in place; the next scroll/query change retries.
    } finally {
      if (token === revision) pendingChunks.delete(chunkIndex);
    }
  })();
  pendingChunks.set(chunkIndex, promise);
  return promise;
}

function loadRange(start: number, end: number) {
  if (!window.api?.queryRows) return;
  const token = revision;
  const center = Math.floor(start / CHUNK);
  void (async () => {
    // First chunk also discovers the total; later chunks are keyed to the query.
    let firstIndex = Math.floor(start / CHUNK);
    const lastIndex = Math.max(firstIndex, Math.floor(Math.max(0, end - 1) / CHUNK));
    const tasks: Promise<void>[] = [];
    for (let chunk = firstIndex; chunk <= lastIndex; chunk++) {
      if (!loadedChunks.has(chunk)) tasks.push(fetchChunk(chunk, token));
    }
    if (tasks.length) await Promise.all(tasks);
    if (token !== revision) return;
    // If the first response revealed a larger total, fill the viewport range as well.
    if (total.value > 0) {
      const maxChunk = Math.floor(Math.max(0, total.value - 1) / CHUNK);
      const visibleEnd = Math.min(total.value - 1, Math.floor(Math.max(0, end - 1) / CHUNK));
      for (let chunk = Math.min(maxChunk, center - 1); chunk <= Math.min(maxChunk, visibleEnd + 1); chunk++) {
        if (chunk >= 0 && !loadedChunks.has(chunk)) void fetchChunk(chunk, token);
      }
    }
  })();
}

watch(
  () => props.queryKey,
  async () => {
    revision++;
    queryEpoch.value = revision;
    total.value = 0;
    state.remoteTotals[props.totalKey || props.storageKey] = 0;
    loadedChunks.clear();
    pendingChunks.clear();
    rows.value = [];
    await nextTick();
  },
  { immediate: true },
);

</script>

<template>
  <DataTable
    :columns="columns"
    :rows="rows"
    :total="total"
    :query-key="queryKey + '|' + queryEpoch"
    remote
    :storage-key="storageKey"
    :population="population"
    :selectable="selectable"
    :selected-ids="selectedIds"
    :row-color="rowColor"
    :empty-text="emptyText"
    @range="loadRange"
    @update:selected-ids="$emit('update:selectedIds', $event)"
  />
</template>

<script setup lang="ts">
import { computed, ref } from 'vue';
import { state, remoteTableEnabled, remoteRowsRequest, remoteRowsKey } from '../stores/state';
import DataTable from '../components/DataTable.vue';
import RemoteRowsTable from '../components/RemoteRowsTable.vue';
import type { Column } from '../components/DataTable.vue';
import FilterSidebar from '../components/FilterSidebar.vue';
import FilterChips from '../components/FilterChips.vue';
import BulkBar from '../components/BulkBar.vue';
import PlayerPreview from '../components/PlayerPreview.vue';
import EmptyState from '../components/EmptyState.vue';
import { fmtWage, fmtDate } from '../lib/format';
import {
  natsLabel,
  clubLabel,
  getAge,
  jobLabel,
  preferredJobLabel,
  currentJobLabel,
  STAFF_TRAINING_CATEGORIES,
  staffTrainingStars,
} from '../lib/models';

const staffTrainingLabel: Record<string, string> = {
  coachAttTac: 'Att/Tac',
  coachAttTech: 'Att/Tech',
  coachDefTac: 'Def/Tac',
  coachDefTech: 'Def/Tech',
  coachPossTac: 'Poss/Tac',
  coachPossTech: 'Poss/Tech',
  coachFitStrength: 'Fit Strength',
  coachFitQuickness: 'Fit Quickness',
  coachGkStop: 'GK Stop',
  coachGkHandleDist: 'GK Handle/Dist',
  coachSetPieces: 'Set Pieces',
};

const columns: Column[] = [
  { key: 'name', label: 'Name', width: 180, sticky: true },
  { key: 'age', label: 'Age', width: 50, align: 'right', format: (_v, row) => String(getAge(row) ?? '–') },
  {
    key: 'job',
    label: 'Preferred Job',
    width: 150,
    format: (_v, row) => preferredJobLabel(row) || jobLabel(row) || '–',
  },
  {
    key: 'currentJob',
    label: 'Current Role',
    width: 150,
    format: (_v, row) => currentJobLabel(row) || '–',
  },
  { key: 'club', label: 'Club', width: 175, format: (_v, row) => clubLabel(row) },
  { key: 'nat', label: 'Nationality', width: 115, format: (_v, row) => natsLabel(row) },
  { key: 'ca', label: 'CA', width: 56, align: 'right', format: (v) => (v == null ? '–' : String(v)) },
  { key: 'pa', label: 'PA', width: 56, align: 'right', format: (v) => (v == null ? '–' : String(v)) },
  { key: 'wage', label: 'Wage', width: 100, align: 'right', format: (_v, row) => fmtWage(row.wage) },
  { key: 'expires', label: 'Expires', width: 110, format: (_v, row) => fmtDate(row.expires) },
  { key: 'clubRep', label: 'Club Rep', width: 85, align: 'right', defHidden: true },
  { key: 'worldRep', label: 'World Rep', width: 85, align: 'right', defHidden: true },
  ...STAFF_TRAINING_CATEGORIES.map((cat) => ({
    key: cat.key,
    label: staffTrainingLabel[cat.key] ?? cat.key,
    width: 88,
    align: 'right' as const,
    format: (_v: any, row: any) => {
      const s = staffTrainingStars(row, cat);
      return s == null ? '–' : String(Number.isInteger(s) ? s : s.toFixed(1));
    },
  })),
];

const rows = computed<any[]>((previous) => state.mode === 'staff' ? state.filtered : previous ?? []);
const selectedIds = ref<Set<number>>(new Set());
const remote = remoteTableEnabled();
const remoteRequest = computed(() => remoteRowsRequest('staff'));
const remoteKey = computed(() => remoteRowsKey('staff'));
</script>

<template>
  <section class="flex h-full min-h-0 gap-3">
    <div class="flex w-64 shrink-0 flex-col gap-2">
      <FilterSidebar mode="staff" class="min-h-0 flex-1" />
    </div>
    <div class="flex min-h-0 min-w-0 flex-1 flex-col gap-2">
      <RemoteRowsTable
        v-if="remote"
        :columns="columns"
        :request="remoteRequest"
        :query-key="remoteKey"
        total-key="staff"
        storage-key="staff"
        population="staff"
        empty-text="No staff match these filters."
        selectable
        :selected-ids="selectedIds"
        @update:selected-ids="selectedIds = $event"
      />
      <template v-else>
        <EmptyState v-if="!rows.length" message="No staff match these filters." />
        <DataTable
          v-else
          :columns="columns"
          :rows="rows"
          storage-key="staff"
          population="staff"
          selectable
          :selected-ids="selectedIds"
          @update:selected-ids="selectedIds = $event"
        />
      </template>
    </div>
  </section>
</template>

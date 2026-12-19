<script setup lang="ts">
import UiButton from './ui/UiButton.vue';
import ClubFilterAutocomplete from './ClubFilterAutocomplete.vue';
import UiInput from './ui/UiInput.vue';
import { computed } from 'vue';
import type { ClubColumn, ClubFilters, ClubRange } from '../lib/analysis';

const props = defineProps<{
  nations: string[];
  divisions: string[];
  activeDivisions: string[];
  columns: ClubColumn[];
}>();

const filters = defineModel<ClubFilters>({ required: true });

const rangeColumns = computed(() =>
  props.columns.filter((column) => (column.num || column.money) && column.key !== 'bestXi'),
);
function rangeFor(key: string): ClubRange {
  return filters.value.ranges[key] || (filters.value.ranges[key] = { min: '', max: '' });
}

function clear(): void {
  filters.value.name = '';
  filters.value.nation = '';
  filters.value.division = '';
  filters.value.ranges = {};
}

</script>

<template>
  <aside class="flex h-full min-h-0 w-full flex-col gap-3 overflow-y-auto rounded-md border border-slate-700 bg-slate-900 p-3 text-xs">
    <section class="flex flex-col gap-1.5">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Search</h3>
      <UiInput
        v-model="filters.name"
        class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full"
        type="search"
        placeholder="Search clubs"
      />
    </section>

    <section class="flex flex-col gap-1.5">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-500">Origin</h3>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        Nation
        <ClubFilterAutocomplete
          v-model="filters.nation"
          input-id="club-nation-filter"
          :options="nations"
          placeholder="Search nation"
          input-label="Nation"
        />
      </label>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        Division
        <ClubFilterAutocomplete
          v-model="filters.division"
          input-id="club-division-filter"
          :options="divisions"
          :active-options="activeDivisions"
          top-label="Active leagues"
          placeholder="Search division"
          input-label="Division"
        />
      </label>
    </section>

    <details v-if="rangeColumns.length" class="flex flex-col gap-1.5">
      <summary class="cursor-pointer text-xs font-bold uppercase tracking-wider text-slate-500">
        Club ranges
      </summary>
      <div class="mt-1 flex flex-col gap-2">
        <label v-for="column in rangeColumns" :key="column.key" class="flex flex-col gap-1 text-xs text-slate-400">
          {{ column.label }}
          <span class="flex items-center gap-1">
            <UiInput
              v-model="rangeFor(column.key).min"
              class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1"
              type="number"
              placeholder="Min"
              :aria-label="`${column.label} minimum`"
            />
            <span class="text-slate-600">–</span>
            <UiInput
              v-model="rangeFor(column.key).max"
              class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 min-w-0 flex-1"
              type="number"
              placeholder="Max"
              :aria-label="`${column.label} maximum`"
            />
          </span>
        </label>
      </div>
    </details>

    <UiButton
      type="button"
      class="mt-1 rounded border border-slate-700 px-2 py-1.5 text-xs text-slate-300 hover:bg-white/5"
      @click="clear"
    >
      Clear filters
    </UiButton>
  </aside>
</template>

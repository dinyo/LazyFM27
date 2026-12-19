<script setup lang="ts">
import UiButton from './ui/UiButton.vue';
import UiInput from './ui/UiInput.vue';
import UiSelect from './ui/UiSelect.vue';
import { computed, ref } from 'vue';
import type { ClubColumn, ClubFilters, ClubRange } from '../lib/analysis';

const props = defineProps<{
  nations: string[];
  divisions: string[];
  activeDivisions: string[];
  columns: ClubColumn[];
}>();

const filters = defineModel<ClubFilters>({ required: true });
const LARGE_OPTION_LIMIT = 250;

const rangeColumns = computed(() =>
  props.columns.filter((column) => (column.num || column.money) && column.key !== 'bestXi'),
);
const manyNations = computed(() => props.nations.length > LARGE_OPTION_LIMIT);
const nationOptions = computed(() => [{ value: '', label: 'All nations' }, ...props.nations.map((value) => ({ value, label: value }))]);
const divisionSuggestionsOpen = ref(false);
const highlightedDivision = ref(-1);
const filteredDivisionOptions = computed(() => {
  const query = filters.value.division.trim().toLocaleLowerCase();
  if (!query) return props.activeDivisions.slice(0, 12);
  return props.divisions
    .filter((division) => division.toLocaleLowerCase().includes(query))
    .sort((a, b) => a.localeCompare(b))
    .slice(0, 50);
});

function rangeFor(key: string): ClubRange {
  return filters.value.ranges[key] || (filters.value.ranges[key] = { min: '', max: '' });
}

function clear(): void {
  filters.value.name = '';
  filters.value.nation = '';
  filters.value.division = '';
  filters.value.ranges = {};
}

function openDivisionSuggestions(): void {
  divisionSuggestionsOpen.value = true;
  highlightedDivision.value = -1;
}

function closeDivisionSuggestions(): void {
  window.setTimeout(() => {
    divisionSuggestionsOpen.value = false;
    highlightedDivision.value = -1;
  }, 120);
}

function selectDivision(division: string): void {
  filters.value.division = division;
  divisionSuggestionsOpen.value = false;
  highlightedDivision.value = -1;
}

function onDivisionKeydown(event: KeyboardEvent): void {
  const options = filteredDivisionOptions.value;
  if (event.key === 'ArrowDown') {
    event.preventDefault();
    divisionSuggestionsOpen.value = true;
    highlightedDivision.value = options.length
      ? (highlightedDivision.value + 1) % options.length
      : -1;
  } else if (event.key === 'ArrowUp') {
    event.preventDefault();
    divisionSuggestionsOpen.value = true;
    highlightedDivision.value = options.length
      ? (highlightedDivision.value - 1 + options.length) % options.length
      : -1;
  } else if (event.key === 'Enter' && divisionSuggestionsOpen.value && highlightedDivision.value >= 0) {
    event.preventDefault();
    const option = options[highlightedDivision.value];
    if (option) selectDivision(option);
  } else if (event.key === 'Escape') {
    divisionSuggestionsOpen.value = false;
    highlightedDivision.value = -1;
  }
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
        <UiInput
          v-if="manyNations"
          v-model="filters.nation"
          class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full"
          type="search"
          placeholder="Search nation"
          aria-label="Nation"
        />
        <UiSelect v-else v-model="filters.nation" :options="nationOptions" class="min-w-0 rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 w-full" aria-label="Nation" />
      </label>
      <label class="flex flex-col gap-1 text-xs text-slate-400">
        Division
        <div class="relative">
          <UiInput
            id="club-division-filter"
            v-model="filters.division"
            class="min-w-0 w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400"
            type="search"
            placeholder="Search division"
            role="combobox"
            aria-autocomplete="list"
            aria-controls="club-division-filter-options"
            :aria-expanded="divisionSuggestionsOpen"
            :aria-activedescendant="highlightedDivision >= 0 ? `club-division-option-${highlightedDivision}` : undefined"
            @input="openDivisionSuggestions"
            @focus="openDivisionSuggestions"
            @blur="closeDivisionSuggestions"
            @keydown="onDivisionKeydown"
          />
          <div
            v-if="divisionSuggestionsOpen && filteredDivisionOptions.length"
            id="club-division-filter-options"
            class="absolute left-0 right-0 top-full z-20 mt-1 max-h-56 overflow-y-auto rounded border border-slate-700 bg-slate-900 p-1 shadow-lg"
            role="listbox"
          >
            <div v-if="!filters.division.trim()" class="px-2 py-1 text-xs font-semibold text-slate-500">
              Active leagues
            </div>
            <UiButton
              v-for="(division, index) in filteredDivisionOptions"
              :id="`club-division-option-${index}`"
              :key="division"
              type="button"
              role="option"
              :aria-selected="highlightedDivision === index"
              :class="{ 'bg-emerald-400/20': highlightedDivision === index }"
              class="block w-full truncate rounded px-2 py-1 text-left text-xs text-slate-200 hover:bg-emerald-400/20"
              @mousedown.prevent="selectDivision(division)"
              @mouseenter="highlightedDivision = index"
            >
              {{ division }}
            </UiButton>
          </div>
        </div>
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

<script setup lang="ts">
import { computed, ref } from 'vue';
import UiButton from './ui/UiButton.vue';
import UiInput from './ui/UiInput.vue';

const props = withDefaults(defineProps<{
  inputId: string;
  options: string[];
  activeOptions?: string[];
  topLabel?: string;
  placeholder: string;
  inputLabel: string;
}>(), { activeOptions: () => [], topLabel: '' });

const model = defineModel<string>({ required: true });
const open = ref(false);
const highlighted = ref(-1);
const listId = computed(() => `${props.inputId}-options`);
const visibleOptions = computed(() => {
  const query = model.value.trim().toLocaleLowerCase();
  const source = query || !props.activeOptions.length ? props.options : props.activeOptions;
  const matches = source.filter((option) => !query || option.toLocaleLowerCase().includes(query));
  if (query) matches.sort((a, b) => a.localeCompare(b));
  return matches.slice(0, query ? 50 : 12);
});

function openList(): void {
  open.value = true;
  highlighted.value = -1;
}

function closeList(): void {
  window.setTimeout(() => {
    open.value = false;
    highlighted.value = -1;
  }, 120);
}

function select(option: string): void {
  model.value = option;
  open.value = false;
  highlighted.value = -1;
}

function onKeydown(event: KeyboardEvent): void {
  const options = visibleOptions.value;
  if (event.key === 'ArrowDown') {
    event.preventDefault();
    open.value = true;
    highlighted.value = options.length ? (highlighted.value + 1) % options.length : -1;
  } else if (event.key === 'ArrowUp') {
    event.preventDefault();
    open.value = true;
    highlighted.value = options.length ? (highlighted.value - 1 + options.length) % options.length : -1;
  } else if (event.key === 'Enter' && open.value && highlighted.value >= 0) {
    event.preventDefault();
    const option = options[highlighted.value];
    if (option) select(option);
  } else if (event.key === 'Escape') {
    open.value = false;
    highlighted.value = -1;
  }
}
</script>

<template>
  <div class="relative">
    <UiInput
      :id="inputId"
      v-model="model"
      class="min-w-0 w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-xs text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400"
      type="search"
      :placeholder="placeholder"
      role="combobox"
      aria-autocomplete="list"
      :aria-label="inputLabel"
      :aria-controls="listId"
      :aria-expanded="open"
      :aria-activedescendant="highlighted >= 0 ? `${inputId}-option-${highlighted}` : undefined"
      @input="openList"
      @focus="openList"
      @blur="closeList"
      @keydown="onKeydown"
    />
    <div
      v-if="open && visibleOptions.length"
      :id="listId"
      class="absolute left-0 right-0 top-full z-30 mt-1 max-h-56 overflow-y-auto rounded border border-slate-700 bg-slate-900 p-1 shadow-lg"
      role="listbox"
    >
      <div v-if="!model.trim() && topLabel" class="px-2 py-1 text-xs font-semibold text-slate-500">
        {{ topLabel }}
      </div>
      <UiButton
        v-for="(option, index) in visibleOptions"
        :id="`${inputId}-option-${index}`"
        :key="option"
        type="button"
        role="option"
        :aria-selected="highlighted === index"
        :class="{ 'bg-emerald-400/20': highlighted === index }"
        class="block w-full truncate rounded px-2 py-1 text-left text-xs text-slate-200 hover:bg-emerald-400/20"
        @mousedown.prevent="select(option)"
        @mouseenter="highlighted = index"
      >
        {{ option }}
      </UiButton>
    </div>
  </div>
</template>

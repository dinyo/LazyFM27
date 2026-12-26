<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import UiInput from './ui/UiInput.vue';
import UiButton from './ui/UiButton.vue';

interface AutocompleteOption {
  value: string;
  label?: string;
  detail?: string;
}

const props = withDefaults(
  defineProps<{
    options: AutocompleteOption[];
    placeholder?: string;
    openOnEmpty?: boolean;
    initialOptions?: AutocompleteOption[];
    emptyLabel?: string;
    inputId?: string;
    ariaLabel?: string;
    inputClass?: string;
  }>(),
  {
    placeholder: '',
    openOnEmpty: false,
    initialOptions: undefined,
    emptyLabel: '',
    inputId: undefined,
    ariaLabel: undefined,
    inputClass:
      'w-full rounded border border-slate-700 bg-slate-950 px-2 py-1 text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400',
  },
);

const model = defineModel<string>({ default: '' });
const emit = defineEmits<{ input: []; select: [] }>();
const open = ref(false);
const highlighted = ref(-1);
const listId = computed(() => (props.inputId ? `${props.inputId}-options` : undefined));

function fold(text: string): string {
  return text.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
}

const filtered = computed(() => {
  const query = fold(model.value.trim());
  if (!query) return props.initialOptions ?? (props.openOnEmpty ? props.options : []);
  return props.options.filter((option) => fold(option.label ?? option.value).includes(query));
});

watch(filtered, (options) => {
  if (highlighted.value >= options.length) highlighted.value = -1;
});

function onUpdate(value: string | number | undefined): void {
  model.value = String(value ?? '');
  open.value = true;
  highlighted.value = -1;
  emit('input');
}

function choose(option: AutocompleteOption): void {
  model.value = option.value;
  open.value = false;
  highlighted.value = -1;
  emit('select');
}

function onFocus(): void {
  open.value = true;
  highlighted.value = -1;
}

function onBlur(): void {
  window.setTimeout(() => {
    open.value = false;
    highlighted.value = -1;
  }, 120);
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'ArrowDown') {
    event.preventDefault();
    open.value = true;
    if (filtered.value.length) highlighted.value = (highlighted.value + 1) % filtered.value.length;
  } else if (event.key === 'ArrowUp') {
    event.preventDefault();
    if (filtered.value.length) highlighted.value = highlighted.value <= 0 ? filtered.value.length - 1 : highlighted.value - 1;
  } else if (event.key === 'Enter' && open.value && highlighted.value >= 0) {
    event.preventDefault();
    const option = filtered.value[highlighted.value];
    if (option) choose(option);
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
      :model-value="model"
      :placeholder="placeholder"
      :aria-label="ariaLabel"
      :class="inputClass"
      role="combobox"
      aria-autocomplete="list"
      :aria-controls="listId"
      :aria-expanded="open"
      :aria-activedescendant="highlighted >= 0 && listId ? `${listId}-${highlighted}` : undefined"
      @update:model-value="onUpdate"
      @focus="onFocus"
      @blur="onBlur"
      @keydown="onKeydown"
    />
    <div
      v-if="open && filtered.length"
      :id="listId"
      class="absolute left-0 right-0 top-full z-20 mt-1 max-h-56 overflow-y-auto rounded border border-slate-700 bg-slate-900 p-1 shadow-lg"
      role="listbox"
    >
      <div v-if="!model.trim() && emptyLabel" class="px-2 py-1 font-semibold text-slate-500">{{ emptyLabel }}</div>
      <UiButton
        v-for="(option, index) in filtered"
        :id="listId ? `${listId}-${index}` : undefined"
        :key="option.value"
        type="button"
        role="option"
        :aria-selected="highlighted === index"
        :class="{ 'bg-emerald-400/20': highlighted === index }"
        class="flex w-full items-center justify-between gap-2 rounded px-2 py-1 text-left text-slate-200 hover:bg-emerald-400/20"
        @mousedown.prevent="choose(option)"
        @mouseenter="highlighted = index"
      >
        <span class="truncate">{{ option.label ?? option.value }}</span>
        <span v-if="option.detail" class="shrink-0 tabular-nums text-slate-500">{{ option.detail }}</span>
      </UiButton>
    </div>
  </div>
</template>

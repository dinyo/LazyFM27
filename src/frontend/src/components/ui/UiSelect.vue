<script setup lang="ts">
import { computed } from 'vue';
import { Select } from '@vase-ui/vue/select';
import UiIcon from './UiIcon.vue';

export interface UiSelectOption {
  value: string;
  label: string;
}

const props = withDefaults(
  defineProps<{
    options: UiSelectOption[];
    placeholder?: string;
    ariaLabel?: string;
    class?: string;
    disabled?: boolean;
  }>(),
  { placeholder: 'Select…', ariaLabel: undefined, class: undefined, disabled: false },
);

const model = defineModel<string>();
const items = computed(() => Object.fromEntries(props.options.map((option) => [option.value, option.label])));
</script>

<template>
  <Select.Root v-model="model" :items="items">
    <Select.Trigger
      :aria-label="ariaLabel"
      :disabled="disabled"
      class="inline-flex min-h-7 items-center justify-between gap-2 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-left text-xs text-slate-200 outline-none focus:border-emerald-400 disabled:cursor-not-allowed disabled:opacity-50"
      :class="props.class"
    >
      <Select.Value :placeholder="placeholder" />
      <Select.Icon class="inline-flex text-slate-500"><UiIcon name="chevron-down" /></Select.Icon>
    </Select.Trigger>
    <Select.Portal>
      <Select.Positioner
        side="bottom"
        align="start"
        :side-offset="4"
        :collision-padding="10"
        class="z-[200]"
      >
        <Select.Popup class="z-[200] max-h-[70vh] overflow-y-auto overscroll-contain rounded-lg border border-slate-700 bg-slate-900 p-1 shadow-xl">
          <Select.List>
            <Select.Item
              v-for="option in options"
              :key="option.value"
              :value="option.value"
              class="cursor-pointer rounded px-2 py-1 text-xs text-slate-200 outline-none data-highlighted:bg-emerald-400/20"
            >
              <Select.ItemText>{{ option.label }}</Select.ItemText>
            </Select.Item>
          </Select.List>
        </Select.Popup>
      </Select.Positioner>
    </Select.Portal>
  </Select.Root>
</template>

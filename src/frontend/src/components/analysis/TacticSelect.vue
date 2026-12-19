<script setup lang="ts">
import { computed } from 'vue';
import { Select } from '@vase-ui/vue/select';
import UiIcon from '../ui/UiIcon.vue';
import { XI_SELECTABLE_KEYS } from '../../lib/bestxi';
import { state } from '../../stores/state';

const props = withDefaults(defineProps<{ ariaLabel?: string }>(), {
  ariaLabel: 'Tactic',
});
const model = defineModel<string>({ required: true });
const options = computed(() =>
  [...new Set([...XI_SELECTABLE_KEYS, ...Object.keys(state.xiCustomFormations)])],
);
</script>

<template>
  <Select.Root v-model="model">
    <Select.Trigger
      :aria-label="props.ariaLabel"
      class="inline-flex w-48 min-w-0 max-w-full shrink-0 items-center gap-2 rounded-md border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs font-semibold text-white hover:border-emerald-400"
    >
      <Select.Value class="truncate" />
      <Select.Icon class="shrink-0"><UiIcon name="chevron-down" /></Select.Icon>
    </Select.Trigger>
    <Select.Portal>
      <Select.Positioner
        side="bottom"
        align="end"
        :align-item-with-trigger="false"
        :side-offset="4"
        :collision-padding="12"
        class="z-[1000]"
      >
        <Select.Popup class="z-[1000] max-h-[70vh] min-w-48 max-w-[calc(100vw-2rem)] overflow-y-auto overscroll-contain rounded-md border border-slate-700 bg-slate-900 p-1 shadow-xl">
          <Select.List>
            <Select.Item
              v-for="option in options"
              :key="option"
              :value="option"
              class="cursor-pointer truncate rounded px-2 py-1.5 text-xs text-slate-200 data-highlighted:bg-emerald-400 data-highlighted:text-slate-950"
            >
              <Select.ItemText>{{ option }}</Select.ItemText>
            </Select.Item>
          </Select.List>
        </Select.Popup>
      </Select.Positioner>
    </Select.Portal>
  </Select.Root>
</template>

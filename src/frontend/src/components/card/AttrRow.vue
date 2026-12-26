<script setup lang="ts">
import { computed } from 'vue';
import { abilityColorClass } from '../../lib/models';

const props = defineProps<{
  label: string;
  value: number | null | undefined;
  contribution?: number | null;
  inverse?: boolean;
  odd?: boolean;
}>();

const color = computed(() => abilityColorClass(props.value, props.inverse));
</script>

<template>
  <div
    class="flex min-w-0 items-center justify-between gap-1.5 rounded px-1.5 py-0.5 text-xs leading-tight"
    :class="odd ? 'bg-slate-800/40' : ''"
  >
    <span class="min-w-0 flex-1 truncate text-slate-200">{{ label }}</span>
    <span v-if="contribution != null" class="w-9 shrink-0 text-right text-xs tabular-nums opacity-80" :class="contribution >= 0 ? 'text-emerald-400' : 'text-red-400'">
      {{ contribution >= 0 ? '+' : '' }}{{ contribution.toFixed(2) }}
    </span>
    <span class="min-w-4 shrink-0 text-right font-bold tabular-nums" :class="color">{{ value == null ? '–' : Number.isInteger(value) ? value : value.toFixed(1) }}</span>
  </div>
</template>

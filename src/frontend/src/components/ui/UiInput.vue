<script setup lang="ts">
import { Input } from '@vase-ui/vue/input';

withDefaults(
  defineProps<{
    type?: string;
    placeholder?: string;
    min?: string | number;
    max?: string | number;
    step?: string | number;
    ariaLabel?: string;
    disabled?: boolean;
  }>(),
  { type: 'text', placeholder: '', min: undefined, max: undefined, step: undefined, ariaLabel: undefined, disabled: false },
);

const model = defineModel<string | number>();
</script>

<template>
  <Input
    v-model="model"
    :type="type"
    :placeholder="placeholder"
    :min="min"
    :max="max"
    :step="step"
    :aria-label="ariaLabel"
    :disabled="disabled"
    class="min-w-0 rounded-lg border border-slate-700 bg-slate-950/70 px-2 py-1 text-sm text-slate-200 outline-none placeholder:text-slate-600 focus:border-emerald-400 focus:ring-2 focus:ring-emerald-400/20 disabled:cursor-not-allowed disabled:opacity-50"
  />
</template>

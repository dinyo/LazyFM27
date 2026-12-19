<script setup lang="ts">
import { Button } from '@vase-ui/vue/button';
import UiIcon from './UiIcon.vue';

withDefaults(
  defineProps<{
    variant?: 'primary' | 'secondary' | 'danger' | 'ghost' | 'icon';
    size?: 'sm' | 'md';
    loading?: boolean;
    disabled?: boolean;
  }>(),
  { variant: 'secondary', size: 'sm', loading: false, disabled: false },
);
</script>

<template>
  <Button
    type="button"
    :disabled="disabled || loading"
    class="inline-flex min-h-7 items-center justify-center gap-1.5 rounded-lg border border-slate-700 px-2 py-1 text-xs text-slate-200 transition-colors disabled:cursor-not-allowed disabled:opacity-50"
    :class="[
      size === 'md' ? 'min-h-8 px-3 text-sm' : '',
      variant === 'primary' ? 'border-emerald-400 bg-emerald-400 font-medium text-slate-950 hover:brightness-110' : '',
      variant === 'danger' ? 'border-rose-400/50 text-rose-200 hover:bg-rose-400/10' : '',
      variant === 'ghost' ? 'border-transparent text-slate-400 hover:border-emerald-400 hover:bg-white/5 hover:text-slate-200' : '',
      variant === 'icon' ? 'w-7 px-1' : '',
    ]"
  >
    <UiIcon v-if="loading" name="loader-2" class="animate-spin" />
    <slot />
  </Button>
</template>

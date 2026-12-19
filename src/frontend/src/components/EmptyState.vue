<script setup lang="ts">
import UiButton from './ui/UiButton.vue';
import UiIcon from './ui/UiIcon.vue';
const props = withDefaults(
  defineProps<{
    kind?: 'loading' | 'error' | 'empty';
    message?: string;
    retry?: boolean;
  }>(),
  { kind: 'empty', message: '', retry: false },
);

const emit = defineEmits<{ (e: 'retry'): void }>();

const titles: Record<string, string> = {
  loading: 'Loading data…',
  error: 'Could not load data',
  empty: 'Nothing to show',
};
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col items-center justify-center gap-2 text-center">
    <UiIcon
      class="text-2xl opacity-70"
      :name="props.kind === 'error' ? 'alert-triangle' : props.kind === 'loading' ? 'loader-2' : 'inbox'"
    />
    <div class="text-sm font-medium">{{ titles[props.kind] }}</div>
    <p v-if="props.message" class="max-w-md text-xs text-slate-400">{{ props.message }}</p>
    <UiButton
      v-if="props.retry"
      class="mt-1 rounded border border-slate-700 px-3 py-1 text-xs text-emerald-300 hover:bg-white/5"
      @click="emit('retry')"
    >
      Retry
    </UiButton>
  </div>
</template>

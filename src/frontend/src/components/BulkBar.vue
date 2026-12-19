<script setup lang="ts">
import UiButton from './ui/UiButton.vue';
// Compact action bar for the current bulk selection. It only renders when rows
// are selected and the current view supports shortlisting.
import { computed } from 'vue';

const props = defineProps<{
  count: number;
  mode: 'players' | 'shortlist' | 'myplayer' | 'staff' | string;
}>();

const emit = defineEmits<{
  (e: 'add'): void;
  (e: 'clear'): void;
}>();

const visible = computed(() => props.count > 0 && props.mode !== 'staff');
const removing = computed(() => props.mode === 'shortlist');
</script>

<template>
  <div
    v-if="visible"
    class="flex flex-wrap items-center gap-2 rounded-md border border-slate-700 bg-slate-900 px-2 py-1.5 text-xs"
  >
    <span class="text-slate-300">{{ count }} selected</span>
    <slot />
    <UiButton
      v-if="removing"
      type="button"
      class="rounded border border-rose-400/40 px-2 py-1 font-medium text-rose-300 transition hover:bg-rose-400/10"
      @click="emit('add')"
    >
      Remove from shortlist
    </UiButton>
    <UiButton
      v-else
      type="button"
      class="rounded bg-emerald-400 px-2 py-1 font-medium text-slate-950 transition hover:brightness-110"
      @click="emit('add')"
    >
      Add to shortlist
    </UiButton>
    <UiButton
      type="button"
      class="rounded px-2 py-1 text-slate-400 transition hover:bg-white/5 hover:text-slate-200"
      @click="emit('clear')"
    >
      Clear
    </UiButton>
  </div>
</template>

<script setup lang="ts">
import UiCheckbox from './ui/UiCheckbox.vue';
import { autoPreview, displayAllMeta } from '../lib/playerPreview';
</script>

<template>
  <div class="ml-auto flex shrink-0 items-center gap-2">
    <label class="flex cursor-pointer items-center gap-1 text-xs text-slate-400 hover:text-slate-200" title="Show effective Meta and PA Meta for every position as columns">
      <UiCheckbox v-model="displayAllMeta" aria-label="Display All Meta Stats" />
      Display All Meta Stats
    </label>
    <button
      type="button"
      class="flex shrink-0 items-center gap-1 rounded px-2 py-1 text-xs hover:bg-white/10"
      :class="autoPreview ? 'bg-emerald-400/10 text-emerald-300' : 'text-slate-400'"
      :aria-pressed="autoPreview"
      title="Automatically preview selected players. Click the highlighted row again or press Space to toggle the card. Esc closes it."
      @click="autoPreview = !autoPreview"
    >
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
        <rect x="3" y="3" width="18" height="18" rx="2" />
        <path d="M15 3v18" />
      </svg>
      Auto preview
    </button>
  </div>
</template>

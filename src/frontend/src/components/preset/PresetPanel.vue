<script setup lang="ts">
import UiFileInput from '../ui/UiFileInput.vue';
import UiButton from '../ui/UiButton.vue';
import { ref } from 'vue';
import { applyPreset, activeKey, activePreset, builtIns, presetBusy, presetError, loadBuiltIn, changeProjection, projectionMode, type PresetData } from '../../lib/presets';
import WeightEditor from './WeightEditor.vue';

const editorOpen = ref(false);
const error = ref('');

async function onFile(e: Event) {
  const input = e.target as HTMLInputElement;
  const file = input.files?.[0];
  if (!file) return;
  error.value = '';
  try {
    const data = JSON.parse(await file.text()) as PresetData;
    if (data.baseline == null || !data.position_weights) throw new Error('Missing baseline or position_weights');
    applyPreset(data, 'custom');
  } catch (err) {
    error.value = `Could not load preset: ${err instanceof Error ? err.message : String(err)}`;
  }
  input.value = '';
}
</script>

<template>
  <fieldset class="min-w-0 space-y-3" :disabled="presetBusy" :aria-busy="presetBusy">
    <div class="flex items-center justify-between gap-3">
      <h3 class="text-xs font-bold uppercase tracking-wider text-slate-400">Meta preset</h3>
      <span class="rounded-full border border-sky-500/40 bg-sky-500/10 px-2 py-0.5 text-xs text-sky-300">
        {{ activeKey === 'custom' ? `Custom: ${activePreset.name}` : activePreset.name }}
      </span>
    </div>

    <div class="space-y-2">
      <div v-for="b in builtIns" :key="b.key" class="rounded-lg border border-slate-700/60 bg-slate-800/30 p-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="min-w-0">
            <div class="text-sm font-semibold text-slate-200">{{ b.label }}</div>
            <div class="text-xs text-slate-500">{{ b.note }}</div>
          </div>
          <div class="flex shrink-0 gap-2">
            <UiButton
              class="rounded border border-slate-600 px-2 py-1 text-xs text-slate-300 hover:border-sky-500 hover:text-sky-300"
              :class="activeKey === b.key ? 'border-sky-500/60 text-sky-300' : ''"
              @click="loadBuiltIn(b.key)"
            >
              {{ activeKey === 'custom' ? 'Restore Match Lab' : 'Reload' }}
            </UiButton>
          </div>
        </div>
      </div>
    </div>

    <div class="flex flex-wrap items-center gap-3">
      <UiButton
        class="rounded border border-slate-600 bg-slate-800 px-3 py-1.5 text-xs text-slate-300 hover:border-sky-500 hover:text-sky-300"
        @click="editorOpen = true"
      >
        Edit weights
      </UiButton>
      <label class="cursor-pointer rounded border border-slate-700 px-3 py-1.5 text-xs text-slate-400 hover:border-slate-500 hover:text-slate-200">
        Load JSON file
        <UiFileInput accept="application/json,.json" aria-label="Import preset JSON" @change="onFile" />
      </label>
    </div>
    <p v-if="presetBusy" role="status" class="text-xs text-sky-300">Updating player scores…</p>
    <p v-if="error || presetError" role="alert" class="text-xs text-rose-300">{{ error || presetError }}</p>

    <fieldset class="space-y-2 border-t border-slate-700 pt-3 text-xs">
      <legend class="pr-2 font-semibold text-slate-200">PA Meta &amp; attribute projection</legend>
      <label class="flex cursor-pointer items-start gap-2">
        <input type="radio" name="projection" class="accent-emerald-400" :checked="projectionMode === 'new'" @click.prevent="changeProjection('new')" />
        <span>New (default)<span class="block text-slate-400">Conservative yearly growth using age, position, personality and remaining potential. Rounds attributes down: 17.8 → 17.</span></span>
      </label>
      <label class="flex cursor-pointer items-start gap-2">
        <input type="radio" name="projection" class="accent-emerald-400" :checked="projectionMode === 'legacy'" @click.prevent="changeProjection('legacy')" />
        <span>Legacy<span class="block text-slate-400">Uses CA and PA attribute profiles. Rounds to the nearest whole number.</span></span>
      </label>
    </fieldset>
    <WeightEditor v-model:open="editorOpen" />
  </fieldset>
</template>

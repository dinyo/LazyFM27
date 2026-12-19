<script setup lang="ts">
import { computed } from 'vue';
import { currentJobLabel, preferredJobLabel, staffAttrName, staffTrainingStars } from '../../lib/models';
import AttrRow from './AttrRow.vue';

const props = defineProps<{ player: any }>();

// Curated coaching categories whose inputs are present in FM staff dumps.
const TRAINING = [
  { key: 'coachAttTac', label: 'Attacking / Tactical', main: 'attacking', secondary: 'tactical' },
  { key: 'coachAttTech', label: 'Attacking / Technical', main: 'attacking', secondary: 'technical' },
  { key: 'coachDefTac', label: 'Defending / Tactical', main: 'defending', secondary: 'tactical' },
  { key: 'coachDefTech', label: 'Defending / Technical', main: 'defending', secondary: 'technical' },
  { key: 'coachPossTac', label: 'Possession / Tactical', main: 'possession', secondary: 'tactical' },
  { key: 'coachPossTech', label: 'Possession / Technical', main: 'possession', secondary: 'technical' },
  { key: 'coachFitStrength', label: 'Fitness / Strength', main: 'fitness', single: true },
  { key: 'coachGkStop', label: 'GK Shot Stopping', main: 'gkShotStopping', single: true },
  { key: 'coachSetPieces', label: 'Set Pieces', main: 'setPieces', secondary: 'tacticalKnowledge' },
] as const;

const attrs = computed(() =>
  Object.entries(props.player?.staffAttrs || {})
    .filter(([, v]) => Number(v) > 0)
    .sort((a, b) => Number(b[1]) - Number(a[1])),
);
const interests = computed(() =>
  Object.entries(props.player?.jobInterests || {})
    .filter(([, v]) => Number.isInteger(v) && Number(v) >= 0 && Number(v) <= 20)
    .sort((a, b) => Number(b[1]) - Number(a[1])),
);
const stars = computed(() =>
  TRAINING.map((c) => [c.label, staffTrainingStars(props.player, c)] as const).filter(([, v]) => v != null),
);
</script>

<template>
  <div class="space-y-3">
    <div class="flex flex-wrap gap-x-6 gap-y-1 text-xs">
      <div><span class="text-slate-400">Preferred job</span> <span class="text-slate-200">{{ preferredJobLabel(player) || '–' }}</span></div>
      <div v-if="currentJobLabel(player)"><span class="text-slate-400">Current role</span> <span class="text-slate-200">{{ currentJobLabel(player) }}</span></div>
    </div>

    <section v-if="attrs.length">
      <h3 class="mb-1 border-b border-slate-700/70 pb-1 text-xs font-bold uppercase tracking-wider text-slate-500">Staff attributes</h3>
      <div class="grid grid-cols-1 gap-x-6 sm:grid-cols-2">
        <AttrRow
          v-for="([k, v], i) in attrs"
          :key="k"
          :label="staffAttrName(k)"
          :value="Number(v)"
          :odd="i % 2 === 1"
        />
      </div>
    </section>

    <section v-if="stars.length">
      <h3 class="mb-1 border-b border-slate-700/70 pb-1 text-xs font-bold uppercase tracking-wider text-slate-500">Training stars</h3>
      <div class="grid grid-cols-1 gap-x-6 sm:grid-cols-2">
        <div v-for="([label, value], i) in stars" :key="label" class="flex justify-between px-2 py-1 text-xs" :class="i % 2 ? 'bg-slate-800/40' : ''">
          <span class="text-slate-400">{{ label }}</span>
          <span class="font-semibold tabular-nums text-amber-300">{{ Number(value).toFixed(1) }}</span>
        </div>
      </div>
    </section>

    <section v-if="interests.length">
      <h3 class="mb-1 border-b border-slate-700/70 pb-1 text-xs font-bold uppercase tracking-wider text-slate-500">Job interests</h3>
      <p class="mb-1 text-xs text-slate-500">FM role preferences on a 0 to 20 scale.</p>
      <div class="grid grid-cols-1 gap-x-6 sm:grid-cols-2">
        <div v-for="([role, value], i) in interests" :key="role" class="flex justify-between px-2 py-1 text-xs" :class="i % 2 ? 'bg-slate-800/40' : ''">
          <span class="truncate text-slate-400">{{ role }}</span>
          <span class="tabular-nums text-slate-200">{{ value }}/20</span>
        </div>
      </div>
    </section>
  </div>
</template>

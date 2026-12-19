<script setup lang="ts">
import { computed } from 'vue';
import { metricValueColorClass, type RankPopulation } from '../../lib/rankings';

const props = withDefaults(defineProps<{
  ca?: number | null;
  pa?: number | null;
  hidden?: boolean;
  population?: RankPopulation;
}>(), { population: 'players' });
const has = computed(() => props.ca != null || props.pa != null);
const width = (v?: number | null) => `${Math.min(100, Math.max(0, (v ?? 0) / 2))}%`;
const caClass = computed(() => metricValueColorClass('ca', props.ca, props.population));
const paClass = computed(() => metricValueColorClass('pa', props.pa, props.population));
</script>

<template>
  <div
    v-if="has && !hidden"
    class="my-2"
  >
    <div class="mb-1 flex items-center justify-between text-xs leading-tight text-slate-200">
        <span><span class="mr-1 text-slate-500">CA</span> <b :class="caClass">{{ ca ?? '–' }}</b></span>
        <span><span class="mr-1 text-slate-500">PA</span> <b :class="paClass">{{ pa ?? '–' }}</b></span>
    </div>
    <div class="relative h-2 overflow-hidden rounded bg-slate-700">
      <div class="absolute inset-y-0 left-0 rounded bg-emerald-400/30" :style="{ width: width(pa) }" />
      <div class="absolute inset-y-0 left-0 rounded bg-sky-400" :style="{ width: width(ca) }" />
    </div>
  </div>
</template>

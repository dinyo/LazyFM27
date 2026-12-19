<script setup lang="ts">
import UiButton from '../ui/UiButton.vue';
import UiIcon from '../ui/UiIcon.vue';
import { computed } from 'vue';
import { fmtMeta, remainingByPosition, type Player, type ScoreIndex } from '../../lib/bestxi';
import { metricValueColorClass } from '../../lib/rankings';

const props = withDefaults(defineProps<{
  players: Player[];
  scores: ScoreIndex;
  threshold?: number;
  label?: string;
  scoreLabel?: string;
  scoreKey?: 'meta' | 'metapa';
}>(), { threshold: 15, label: 'Remaining players', scoreLabel: 'Meta', scoreKey: 'meta' });

const emit = defineEmits<{
  ignore: [id: number | string];
  select: [player: Player];
}>();

const groups = computed(() => remainingByPosition(props.players, props.scores, props.threshold));
const total = computed(() => new Set(groups.value.flatMap((g) => g.rows.map((r) => r.player.id))).size);

function scoreClass(score: number | null, pos: string): string {
  if (score == null) return 'text-slate-400';
  const ranked = metricValueColorClass(props.scoreKey, score, 'players', pos);
  if (ranked) return ranked;
  if (score >= 16) return 'text-emerald-300';
  if (score >= 13) return 'text-lime-300';
  if (score >= 10) return 'text-amber-300';
  if (score >= 8) return 'text-orange-300';
  return 'text-rose-300';
}
</script>

<template>
   <section class="min-w-0 rounded-xl border border-slate-700 bg-slate-900">
     <header class="flex items-center justify-between border-b border-slate-700 px-4 py-2.5">
      <h3 class="text-sm font-semibold text-slate-100">{{ label }}</h3>
      <span class="rounded-full bg-slate-950 px-2 py-0.5 text-xs text-slate-400">{{ total }}</span>
    </header>
    <div class="grid grid-cols-4 gap-2 border-b border-slate-700 px-4 py-1.5 text-xs uppercase tracking-wide text-slate-400">
      <span>Name</span><span class="text-center leading-tight">Min position proficiency</span><span class="text-right">{{ scoreLabel }}</span><span></span>
    </div>
    <div v-if="!groups.length" class="px-4 py-6 text-center text-xs text-slate-400">No players left to show.</div>
     <div v-else class="max-h-96 overflow-y-auto px-4 py-2">
       <section v-for="group in groups" :key="group.pos" class="mb-3 last:mb-0">
         <h4 class="mb-1 flex items-center justify-between text-xs font-semibold text-emerald-300">
           {{ group.pos }} <span class="font-normal text-slate-400">{{ group.rows.length }}</span>
        </h4>
        <div v-for="row in group.rows" :key="`${group.pos}-${row.player.id}`"
              class="grid grid-cols-4 items-center gap-2 rounded px-1 py-0.5 text-xs hover:bg-white/5">
          <UiButton type="button" class="truncate text-left text-slate-200 hover:text-emerald-300" :title="row.player.name"
                  @click="emit('select', row.player)">{{ row.player.name }}</UiButton>
          <span class="text-center tabular-nums text-slate-400">{{ row.proficiency ?? '–' }}</span>
           <span class="text-right font-medium tabular-nums" :class="scoreClass(row.score, group.pos)">
            {{ fmtMeta(row.score) }}
          </span>
          <UiButton type="button" class="rounded border border-rose-400/30 px-1 text-xs text-rose-300 hover:bg-rose-400/20"
                  :aria-label="`Ignore ${row.player.name}`" :title="`Ignore ${row.player.name}`"
                  @click="emit('ignore', row.player.id)"><UiIcon name="x" /></UiButton>
        </div>
      </section>
    </div>
  </section>
</template>

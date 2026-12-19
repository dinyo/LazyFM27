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
  positions?: string[];
}>(), { threshold: 15, label: 'Remaining players', scoreLabel: 'Meta', scoreKey: 'meta' });

const emit = defineEmits<{
  ignore: [id: number | string];
  select: [player: Player];
}>();

const groups = computed(() => {
  const all = remainingByPosition(props.players, props.scores, props.threshold);
  if (!props.positions) return all;
  const byPosition = new Map(all.map(group => [group.pos, group]));
  return props.positions.map(pos => byPosition.get(pos) ?? { pos, rows: [] });
});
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
   <section class="flex min-h-0 min-w-0 flex-col overflow-hidden rounded-xl border border-slate-700 bg-slate-900">
     <header class="flex items-center justify-between border-b border-slate-700 px-4 py-2.5">
      <h3 class="text-sm font-semibold text-slate-100">{{ label }}</h3>
      <span class="rounded-full bg-slate-950 px-2 py-0.5 text-xs text-slate-400">{{ total }}</span>
    </header>
    <div class="grid grid-cols-[minmax(0,1fr)_2.5rem_3.5rem_1.75rem] gap-2 border-b border-slate-700 bg-slate-800/60 px-3 py-2 text-[10px] uppercase tracking-wide text-slate-400">
      <span>Name</span><span class="text-center" title="Position proficiency">Prof</span><span class="text-right">{{ scoreLabel }}</span><span></span>
    </div>
    <div v-if="!groups.length" class="px-4 py-6 text-center text-xs text-slate-400">No players left to show.</div>
     <div v-else class="min-h-0 flex-1 overflow-y-auto px-3 py-2 [scrollbar-gutter:stable]">
        <section v-for="group in groups" :key="group.pos" class="mb-3 border-b border-slate-800 pb-2 last:mb-0 last:border-b-0 last:pb-0">
          <h4 class="mb-1.5 flex items-center justify-between rounded-md border border-emerald-800/70 bg-emerald-950/50 px-2 py-1.5 text-xs font-bold text-emerald-200">
            {{ group.pos }} <span class="rounded-full bg-slate-950/80 px-1.5 py-0.5 font-medium text-slate-300">{{ group.rows.length }}</span>
        </h4>
        <p v-if="!group.rows.length" class="py-2 text-xs text-slate-500">No eligible players</p>
        <div v-for="(row, index) in group.rows" :key="`${group.pos}-${row.player.id}`"
              class="grid grid-cols-[minmax(0,1fr)_2.5rem_3.5rem_1.75rem] items-center gap-2 border-b border-slate-800 py-2 text-xs hover:bg-white/5"
              :class="index % 2 ? 'bg-slate-800/30' : ''">
          <button type="button" class="min-w-0 truncate text-left text-slate-200 hover:text-emerald-300" :title="row.player.name"
                  @click="emit('select', row.player)">{{ row.player.name }}</button>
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

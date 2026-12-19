<script setup lang="ts">
import UiButton from '../ui/UiButton.vue';
import UiIcon from '../ui/UiIcon.vue';
import type { Player, ScoredSlot } from '../../lib/bestxi';
import { fmtMeta } from '../../lib/bestxi';
import { metricValueColorClass } from '../../lib/rankings';

const props = withDefaults(defineProps<{
  lineup: ScoredSlot[];
  title?: string;
  interactive?: boolean;
  compact?: boolean;
  scoreKey?: 'meta' | 'metapa';
}>(), { title: '', interactive: true, compact: false, scoreKey: 'meta' });

const emit = defineEmits<{
  ignore: [id: number | string];
  select: [player: Player];
}>();

const ROLE_LABEL: Record<string, string> = {
  gk: 'Goalkeeper', sk: 'Sweeper Keeper', cd: 'Central Defender', bpd: 'Ball Playing Defender',
  fb: 'Full Back', wb: 'Wing Back',
  dm: 'Defensive Midfielder', dlp: 'Deep Lying Playmaker', bwm: 'Ball Winning Midfielder',
  cm: 'Central Midfielder', b2b: 'Box-to-Box Midfielder', ap: 'Advanced Playmaker',
  wing: 'Winger', if: 'Inside Forward', am: 'Attacking Midfielder',
  af: 'Advanced Forward', poacher: 'Poacher', tm: 'Target Forward', cf: 'Complete Forward',
};

function roleLabel(slot: ScoredSlot): string {
  const side = slot.l < 30 ? 'Left' : slot.l > 70 ? 'Right' : '';
  return `${ROLE_LABEL[slot.role] || slot.role.toUpperCase()}${side ? ` (${side})` : ''}`;
}

function scoreClass(score: number, pos: string): string {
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
  <div class="relative w-full overflow-hidden rounded-xl border border-slate-700 bg-emerald-950"
       :class="compact ? 'h-[330px]' : 'h-[460px]'">
    <div v-if="title" class="absolute left-3 top-2 z-10 text-xs font-semibold uppercase tracking-wide text-emerald-100/80">
      {{ title }}
    </div>
    <div class="pointer-events-none absolute inset-0">
      <div class="absolute left-0 right-0 top-1/2 border-t border-emerald-100/25"></div>
      <div class="absolute left-1/2 top-1/2 h-24 w-24 -translate-x-1/2 -translate-y-1/2 rounded-full border border-emerald-100/25"
           :class="compact ? '' : 'h-32 w-32'"></div>
      <div class="absolute left-1/2 top-0 h-16 w-40 -translate-x-1/2 border-b border-l border-r border-emerald-100/25"
           :class="compact ? '' : 'h-20 w-48'"></div>
      <div class="absolute bottom-0 left-1/2 h-16 w-40 -translate-x-1/2 border-l border-r border-t border-emerald-100/25"
           :class="compact ? '' : 'h-20 w-48'"></div>
    </div>
    <div v-for="(slot, index) in lineup" :key="`${slot.role}-${slot.pos}-${index}`"
         class="absolute z-20 flex -translate-x-1/2 -translate-y-1/2 flex-col items-center"
         :style="{ top: `${slot.t}%`, left: `${slot.l}%` }">
      <UiButton v-if="slot.player" type="button"
                class="rounded border border-emerald-100/20 bg-slate-950/85 px-2 py-0.5 text-xs font-semibold tabular-nums hover:border-emerald-400"
                :class="scoreClass(slot.score, slot.pos)"
              :title="slot.player.name"
              @click="emit('select', slot.player!)">
        {{ fmtMeta(slot.score) }}
      </UiButton>
      <div v-else class="rounded border border-dashed border-emerald-100/30 bg-slate-900/60 px-2 py-0.5 text-xs text-emerald-100/50">
        –
      </div>
       <UiButton v-if="slot.player" type="button" class="max-w-24 truncate text-xs text-slate-100 hover:text-emerald-300"
               :title="slot.player.name" @click="emit('select', slot.player!)">
        {{ slot.player.name }}
      </UiButton>
       <div v-else class="max-w-24 truncate text-xs text-emerald-100/50">Vacant</div>
       <div class="text-xs tracking-wide text-emerald-100/50">{{ roleLabel(slot) }}</div>
        <UiButton v-if="slot.player && interactive" type="button"
                class="absolute -right-3 -top-2 h-5 w-5 rounded-full border border-rose-400/40 bg-slate-950 p-0 text-xs leading-4 text-rose-300 hover:bg-rose-400/20"
              :aria-label="`Ignore ${slot.player.name}`" :title="`Ignore ${slot.player.name}`"
              @click.stop="emit('ignore', slot.player!.id)"><UiIcon name="x" /></UiButton>
    </div>
  </div>
</template>

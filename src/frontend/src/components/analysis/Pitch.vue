<script setup lang="ts">
import { computed } from 'vue';
import UiIcon from '../ui/UiIcon.vue';
import type { Player, ScoredSlot } from '../../lib/bestxi';
import { fmtMeta } from '../../lib/bestxi';
import { metricValueColorClass } from '../../lib/rankings';

const props = withDefaults(defineProps<{
  lineup: ScoredSlot[];
  title?: string;
  interactive?: boolean;
  compact?: boolean;
  scoreKey?: 'meta' | 'metapa' | 'happiness';
}>(), { title: '', interactive: true, compact: false, scoreKey: 'meta' });

const emit = defineEmits<{
  ignore: [id: number | string];
  select: [player: Player];
}>();

const ROLE_LABEL: Record<string, string> = {
  gk: 'GK', sk: 'SK', cd: 'CD', bpd: 'BPD', fb: 'FB', wb: 'WB',
  dm: 'DM', dlp: 'DLP', bwm: 'BWM', cm: 'CM', b2b: 'B2B', ap: 'AP',
  wing: 'W', if: 'IF', am: 'AM', af: 'AF', poacher: 'P', tm: 'TM', cf: 'CF',
};

function roleLabel(slot: ScoredSlot): string {
  const side = slot.l < 30 ? 'Left' : slot.l > 70 ? 'Right' : '';
  return `${ROLE_LABEL[slot.role] || slot.role.toUpperCase()}${side ? ` (${side === 'Left' ? 'L' : 'R'})` : ''}`;
}

const rows = computed(() => {
  const lines = new Map<number, ScoredSlot[]>();
  for (const slot of props.lineup) {
    if (!lines.has(slot.t)) lines.set(slot.t, []);
    lines.get(slot.t)!.push(slot);
  }
  return [...lines.entries()].sort(([a], [b]) => a - b).map(([top, slots]) => {
    slots.sort((a, b) => a.l - b.l);
    // Share space between neighbours while keeping wide players on their flank.
    const columns = slots.length === 2 && slots[0].l >= 30 && slots[1].l <= 70
      ? 2 : Math.max(slots.length, 3);
    let last = 0;
    const cards = slots.map((slot, i) => {
      const preferred = Math.floor(slot.l * columns / 100) + 1;
      last = Math.min(columns - slots.length + i + 1, Math.max(last + 1, preferred));
      return { slot, column: last };
    });
    return { top, columns, cards };
  });
});

function scoreClass(score: number, pos: string): string {
  if (props.scoreKey === 'happiness') return score <= -30 ? 'text-rose-300' : score <= -20 ? 'text-amber-300' : 'text-emerald-300';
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
  <div class="pitch relative w-full rounded-xl border border-emerald-200/20"
       :class="{ compact }" :aria-label="title" role="group">
    <div v-if="compact && title" class="relative px-2 text-xs font-semibold uppercase tracking-wide text-emerald-100/80">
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
    <div v-for="row in rows" :key="row.top" class="relative grid items-center justify-items-center gap-1"
         :style="{ gridTemplateColumns: `repeat(${row.columns}, minmax(0, 1fr))` }">
      <div v-for="{ slot, column } in row.cards" :key="column" class="card"
           :style="{ gridColumn: column }" :class="{ vacant: !slot.player }">
        <button type="button" class="profile" :disabled="!slot.player"
                :title="slot.player?.name" @click="slot.player && emit('select', slot.player)">
          <span class="role">{{ roleLabel(slot) }}</span>
          <span class="name">{{ slot.player?.name || 'Vacant' }}</span>
          <span v-if="slot.player" class="font-bold tabular-nums" :class="scoreClass(slot.score, slot.pos)">
            {{ scoreKey === 'happiness' ? slot.score : fmtMeta(slot.score) }}
          </span>
        </button>
        <button v-if="slot.player && interactive" type="button" class="exclude"
                :aria-label="`Ignore ${slot.player.name}`" :title="`Ignore ${slot.player.name}`"
                @click="emit('ignore', slot.player.id)"><UiIcon name="x" /></button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.pitch {
  display: flex;
  flex-direction: column;
  justify-content: space-around;
  gap: 14px;
  padding: 16px 6px;
  min-height: max-content;
  flex-basis: auto;
  background: repeating-linear-gradient(#ffffff05 0 10%, transparent 10% 20%),
    radial-gradient(ellipse, #10614d, #043a32 80%);
}
.card {
  position: relative;
  width: min(100%, 8rem);
  border: 1px solid #a7f3d044;
  border-radius: 10px;
  background: linear-gradient(160deg, #142a39, #081323);
  box-shadow: 0 4px 9px #001b2066;
}
.card:hover, .card:focus-within { border-color: #6ee7b7; }
.profile {
  display: grid;
  width: 100%;
  gap: 3px;
  padding: 5px 3px;
  text-align: center;
  font-size: .75rem;
  line-height: 1.2;
  color: #f8fafc;
  overflow-wrap: anywhere;
}
.profile:enabled, .exclude { cursor: pointer; }
.name { font-weight: 600; text-wrap: balance; }
.role { font-size: .625rem; font-weight: 700; color: #6ee7b7; letter-spacing: .06em; }
.exclude {
  position: absolute;
  top: -7px;
  right: -3px;
  display: grid;
  place-items: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: #192838;
  border: 1px solid #64748b;
  color: #cbd5e1;
  font-size: 12px;
  opacity: 0;
}
.card:hover .exclude, .card:focus-within .exclude { opacity: 1; }
.exclude:hover { background: #9f1239; color: white; }
@media (hover: none) { .exclude { opacity: 1; } }
.vacant { border-style: dashed; background: #052e2b99; }
.compact { gap: 6px; padding-block: 8px; min-height: 330px; }
.compact .profile { padding-block: 3px; gap: 1px; }
</style>

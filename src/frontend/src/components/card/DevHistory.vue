<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { activeWatch } from '../../lib/activeWatch';
import { fmtDate, fmtMoney } from '../../lib/format';
import { state } from '../../stores/state';

type Pt = { d: string; ca?: number; pa?: number; v?: number };
const props = defineProps<{ player: any }>();
const pts = ref<Pt[]>([]);
const W = 240, H = 70, padL = 34, padR = 8, padT = 8, padB = 12;

async function load() {
  const id = props.player?.id;
  const manager = state.meta?.manager || 'default';
  const saveName = String(state.meta?.saveName || '');
  pts.value = [];
  const api = (window as any).api;
  if (!api?.historySeries || !props.player?.id) return;
  try {
    const r = await api.historySeries(id, saveName, manager);
    if (props.player?.id !== id || String(state.meta?.saveName || '') !== saveName || (state.meta?.manager || 'default') !== manager) return;
    const dates: string[] = r?.dates || [];
    const entries: Record<string, [number, number, number]> = r?.entries || {};
    let cur: [number, number, number] | null = null;
    for (const d of dates) {
      if (entries[d]) cur = entries[d];
      if (cur) pts.value.push({ d, ca: cur[0], pa: cur[1], v: cur[2] });
    }
  } catch {
    // No saved snapshots for this player.
  }
}
activeWatch(watch(() => [props.player?.id, state.meta?.manager, state.meta?.saveName], load, { immediate: true }));

function series(key: 'ca' | 'pa' | 'v') {
  const vals = pts.value.map((p) => p[key]).filter((v): v is number => typeof v === 'number' && v > 0);
  if (!vals.length) return null;
  let lo = Math.min(...vals), hi = Math.max(...vals);
  const mid = (lo + hi) / 2;
  const span = key === 'v' ? Math.max(1, mid * 0.12) : 12;
  if (hi - lo < span) { lo = mid - span / 2; hi = mid + span / 2; }
  const pad = (hi - lo) * 0.08;
  lo -= pad; hi += pad;
  const x = (i: number) => padL + (W - padL - padR) * (pts.value.length === 1 ? 0.5 : i / (pts.value.length - 1));
  const y = (v: number) => padT + (H - padT - padB) * (1 - (v - lo) / (hi - lo));
  let path = '', pen = false;
  pts.value.forEach((p, i) => {
    const v = p[key];
    if (typeof v !== 'number' || v <= 0) { pen = false; return; }
    path += `${pen ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`;
    pen = true;
  });
  return { path, lo, hi, top: fmt(key, Math.max(...vals)), bottom: fmt(key, Math.min(...vals)) };
}
const fmt = (key: string, v: number) => (key === 'v' ? fmtMoney(v) : String(Math.round(v)));
const capa = computed(() => (state.hideCapa ? null : series('ca')));
const pa = computed(() => (state.hideCapa ? null : series('pa')));
const value = computed(() => series('v'));
const show = computed(() => pts.value.length > 1 && !!(capa.value || value.value));
</script>

<template>
  <section v-if="show" class="my-3">
    <h3 class="mb-1 border-b border-slate-700 pb-1 text-xs font-semibold text-emerald-300">Development</h3>
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
      <div v-for="panel in [
        { title: 'CA / PA', items: [{ s: capa, c: 'stroke-emerald-300', l: 'CA' }, { s: pa, c: 'stroke-amber-300', l: 'PA' }] },
        { title: 'Market value', items: [{ s: value, c: 'stroke-emerald-400', l: 'Value' }] },
      ]" :key="panel.title">
        <div v-if="panel.items.some((i) => i.s)" class="min-w-0">
          <div class="mb-0.5 flex items-center justify-between gap-1 text-xs leading-tight text-slate-500">
            <span>{{ panel.title }}</span>
            <span>{{ fmtDate(pts[0].d) }} → {{ fmtDate(pts[pts.length - 1].d) }}</span>
          </div>
          <svg :viewBox="`0 0 ${W} ${H}`" class="block h-20 w-full" preserveAspectRatio="none">
            <line :x1="padL" :y1="H - padB" :x2="W - padR" :y2="H - padB" class="stroke-1 stroke-slate-700" />
            <template v-for="item in panel.items" :key="item.l">
              <path v-if="item.s" :d="item.s.path" class="fill-none stroke-2" :class="item.c" />
            </template>
            <text :x="padL - 3" y="12" class="fill-slate-500 text-xs" text-anchor="end">{{ panel.items[0].s?.top }}</text>
            <text :x="padL - 3" :y="H - padB" class="fill-slate-500 text-xs" text-anchor="end">{{ panel.items[0].s?.bottom }}</text>
          </svg>
        </div>
      </div>
    </div>
  </section>
</template>

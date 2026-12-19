<script setup lang="ts">
import UiButton from '../ui/UiButton.vue';
import { getAge, isFree } from '../../lib/models';
import { fmtDate, fmtMoney, fmtWage } from '../../lib/format';
import { metaScoreWithSynergy } from '../../lib/presets';
import { fmtMeta } from '../../lib/models';
import { metricRankColor, metricValueColorClass, resolveTailwindColor } from '../../lib/rankings';
import { state } from '../../stores/state';

const props = defineProps<{ player: any; compact?: boolean }>();
const label = (k: string) => k.replace(/([a-z])([A-Z])/g, '$1 $2');
const suffix = () => (state.wagePer === 'm' ? '/mo' : state.wagePer === 'y' ? '/yr' : '/wk');
const FIELD: Array<[string, string[]]> = [
  ['Technical & set pieces', ['Crossing', 'Dribbling', 'Finishing', 'FirstTouch', 'Heading', 'LongShots', 'Marking', 'Passing', 'Tackling', 'Technique', 'Corners', 'FreeKicks', 'PenaltyTaking', 'LongThrows']],
  ['Mental', ['Aggression', 'Anticipation', 'Bravery', 'Composure', 'Concentration', 'Decisions', 'Determination', 'Flair', 'Leadership', 'OffTheBall', 'Positioning', 'Teamwork', 'Vision', 'WorkRate']],
  ['Physical', ['Acceleration', 'Agility', 'Balance', 'JumpingReach', 'NaturalFitness', 'Pace', 'Stamina', 'Strength']],
];
const GK_FIELD: Array<[string, string[]]> = [
  ['Goalkeeping', ['AerialReach', 'CommandOfArea', 'Communication', 'Eccentricity', 'FirstTouch', 'Handling', 'Kicking', 'OneOnOnes', 'Passing', 'Punching', 'Reflexes', 'RushingOut', 'Throwing', 'Technique']],
  FIELD[1],
  FIELD[2],
];

// Ported from the original drawPlayerCard: a 500x667 canvas at 2x, drawn entirely with 2D primitives.
function draw(p: any): HTMLCanvasElement {
  const cv = document.createElement('canvas');
  cv.width = 1000; cv.height = 1334;
  const x = cv.getContext('2d')!;
  x.scale(2, 2);
  const W = 500, H = 667;
  const F = (w: number, s: number) => `${w} ${s}px "Segoe UI", system-ui, sans-serif`;
  const color = (className: string, property: 'color' | 'backgroundColor' | 'borderColor' = 'color') =>
    resolveTailwindColor(className, property) || 'transparent';
  const translucent = (
    className: string,
    opacity: number,
    property: 'color' | 'backgroundColor' | 'borderColor' = 'color',
  ) => `color-mix(in srgb, ${color(className, property)} ${opacity * 100}%, transparent)`;
  const background = (className: string) => color(className, 'backgroundColor');
  const P = {
    tx: color('text-slate-200'),
    mu: color('text-slate-400'),
    gr: color('text-emerald-400'),
    am: color('text-amber-400'),
  };
  const tierClass = p.ca >= 150 ? 'text-emerald-400' : p.ca >= 115 ? 'text-sky-400' : 'text-slate-400';
  const tier = color(tierClass);
  const metricColor = (metric: 'ca' | 'pa' | 'meta' | 'metapa', value: number | null | undefined, fallback: string) =>
    metricRankColor(metric, value) || fallback;
  const metricWeight = (metric: 'ca' | 'pa' | 'meta' | 'metapa', value: number | null | undefined): number => {
    const className = metricValueColorClass(metric, value);
    if (className.includes('font-extrabold')) return 800;
    if (className.includes('font-bold') || className === 'text-green-400') return 700;
    return 600;
  };
  const rr = (a: number, b: number, w: number, h: number, r: number) => { x.beginPath(); x.roundRect(a, b, w, h, r); };
  const put = (s: any, f: string, c: string, a: number, b: number, align: CanvasTextAlign = 'left') => { x.font = f; x.fillStyle = c; x.textAlign = align; x.fillText(String(s ?? ''), a, b); };
  const fit = (s: string, max: number, size: number) => { x.font = F(800, size); while (size > 16 && x.measureText(s).width > max) { size--; x.font = F(800, size); } return size; };
  const cut = (s: string, max: number) => { if (x.measureText(s).width <= max) return s; while (s.length > 2 && x.measureText(s + '…').width > max) s = s.slice(0, -1); return s + '…'; };
  const hex = (cx: number, cy: number, r: number) => { x.beginPath(); for (let i = 0; i < 6; i++) { const a = -Math.PI / 2 + i * Math.PI / 3; const px = cx + Math.cos(a) * r, py = cy + Math.sin(a) * r; i ? x.lineTo(px, py) : x.moveTo(px, py); } x.closePath(); };
  const stars = (y: number, val: number) => { for (let i = 0; i < 5; i++) { const cx = 110 + i * 24, f = Math.max(0, Math.min(1, val - i)); x.beginPath(); for (let j = 0; j < 10; j++) { const a = -Math.PI / 2 + j * Math.PI / 5, r = j % 2 ? 5 : 10; const px = cx + Math.cos(a) * r, py = y + Math.sin(a) * r; j ? x.lineTo(px, py) : x.moveTo(px, py); } x.closePath(); x.fillStyle = translucent('border-slate-700', 0.8, 'borderColor'); x.fill(); if (f > 0) { x.save(); x.clip(); x.fillStyle = translucent('text-emerald-400', 0.9); x.fillRect(cx - 12, y - 12, 24 * f, 24); x.restore(); } } };
  const bg = x.createLinearGradient(0, 0, 0, H);
  bg.addColorStop(0, background('bg-slate-800')); bg.addColorStop(1, background('bg-slate-950'));
  rr(0, 0, W, H, 14); x.fillStyle = bg; x.fill();
  x.fillStyle = translucent(tierClass, 0.12); x.fillRect(0, 0, W, 4);
  rr(6, 6, W - 12, H - 12, 10); x.strokeStyle = translucent(tierClass, 0.7); x.lineWidth = 1.5; x.stroke();
  const nm = String(p.name || '?').toUpperCase();
  put(nm, F(800, fit(nm, 300, 26)), P.tx, 22, 48);
  put(cut(String(p.club || '–'), 300), F(600, 12), P.mu, 22, 70);
  put((p.posArr || []).slice(0, 3).join(' · ') || p.pos || '–', F(700, 13), P.tx, 478, 40, 'right');
  put(`${getAge(p) ?? '?'} · ${p.foot || '–'} · ${p.height ? p.height + ' cm' : '–'}`, F(600, 10), P.mu, 478, 60, 'right');
  rr(18, 84, 464, 72, 10); x.fillStyle = translucent('bg-slate-950', 0.5, 'backgroundColor'); x.fill(); x.strokeStyle = translucent('border-slate-700', 0.8, 'borderColor'); x.lineWidth = 1; x.stroke();
  put('CURRENT', F(700, 8), P.mu, 30, 104); put('POTENTIAL', F(700, 8), P.mu, 30, 139);
  stars(112, (p.ca || 0) / 40); stars(147, (p.pa || 0) / 40);
  if (!state.hideCapa) {
     put(
       p.ca ?? '–',
       F(metricWeight('ca', p.ca), 16),
       metricColor('ca', p.ca, tier),
       250,
       116,
     ); put('CA', F(700, 8), P.mu, 280, 116);
     put(
       p.pa ?? '–',
       F(metricWeight('pa', p.pa), 16),
       metricColor('pa', p.pa, P.tx),
       250,
       151,
     ); put('PA', F(700, 8), P.mu, 280, 151);
  }
  const meta = state.hideMeta ? null : metaScoreWithSynergy(p);
   if (meta != null) {
     hex(440, 120, 26); x.fillStyle = background('bg-slate-900'); x.fill(); x.strokeStyle = translucent(tierClass, 0.9); x.lineWidth = 1.4; x.stroke();
     put(fmtMeta(meta), F(metricWeight('meta', meta), 15), metricColor('meta', meta, tier), 440, 126, 'center');
    put('META', F(700, 7), P.mu, 440, 139, 'center');
  }
  const groups = (p.pos === 'GK' ? GK_FIELD : FIELD).map(([title, keys]) => [title, keys.filter((k) => Number(p.attrs?.[k]) > 0).map((k) => [label(k), p.attrs[k]] as [string, number])] as const);
  const cols = [22, 184, 346], rowY = 214;
  groups.forEach(([title, rows], gi) => {
    put(title.toUpperCase(), F(800, 8), P.mu, cols[gi], rowY - 10);
     x.fillStyle = translucent(tierClass, 0.4); x.fillRect(cols[gi], rowY - 6, 138, 1.5);
     rows.slice(0, 15).forEach(([nm2, v], i) => {
       const yy = rowY + i * 15;
       if (i % 2 === 0) { x.fillStyle = translucent('bg-slate-950', 0.35, 'backgroundColor'); x.fillRect(cols[gi] - 4, yy - 10, 146, 14); }
       x.font = F(600, 9); x.fillStyle = translucent('text-slate-200', 0.75); x.textAlign = 'left'; x.fillText(cut(nm2, 100), cols[gi], yy);
      put(v, F(800, 10), v >= 16 ? P.gr : v >= 11 ? P.am : P.mu, cols[gi] + 134, yy, 'right');
    });
  });
   rr(18, 472, 464, 84, 10); x.fillStyle = translucent('bg-slate-950', 0.4, 'backgroundColor'); x.fill(); x.strokeStyle = translucent('border-slate-700', 0.8, 'borderColor'); x.stroke();
  const fx = [34, 150, 266, 382], labs = ['VALUE', 'ASK', 'WAGE', 'CONTRACT'];
  const vals = [fmtMoney(p.value ?? 0), p.fee != null ? fmtMoney(p.fee) : '–', p.wage > 0 ? fmtWage(p.wage) + suffix() : '–', fmtDate(p.expires) || '–'];
  labs.forEach((l, i) => { put(l, F(700, 7), P.mu, fx[i], 492); put(cut(vals[i], 104), F(800, 12), i === 0 ? tier : P.tx, fx[i], 518); });
  const status = isFree(p) ? 'FREE AGENT' : p.notForSale ? 'NOT FOR SALE' : p.listed ? 'TRANSFER LISTED' : p.loanListed ? 'FOR LOAN' : null;
   if (status) { x.font = F(700, 9); const w = x.measureText(status).width + 16; rr(482 - w, 538, w, 19, 9); x.fillStyle = translucent('text-amber-400', 0.14); x.fill(); x.strokeStyle = translucent('text-amber-400', 0.5); x.lineWidth = 1; x.stroke(); put(status, F(700, 9), P.am, 482 - w + 8, 552); }
   x.strokeStyle = translucent('border-slate-700', 0.8, 'borderColor'); x.beginPath(); x.moveTo(24, 590); x.lineTo(476, 590); x.stroke();
  put('FM27' + (state.meta?.gameDate ? ' · ' + fmtDate(state.meta.gameDate) : ''), F(600, 9), P.mu, 24, 616);
  put('FM27 MetaScout', F(800, 15), P.tx, 476, 616, 'right');
  return cv;
}

function save() {
  try {
    draw(props.player).toBlob((blob) => {
      if (!blob) return;
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `LazyFM27-${String(props.player?.name || 'player').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')}.png`;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 5000);
    }, 'image/png');
  } catch {
    /* canvas unavailable */
  }
}
</script>

<template>
  <UiButton
    class="rounded-md border border-slate-600 bg-slate-800 px-1.5 py-1 text-xs text-slate-300 hover:border-sky-500 hover:text-sky-300 disabled:opacity-40"
    :disabled="!player?.attrs"
    title="Save card (PNG)"
    @click="save"
  >
    {{ compact ? '▣' : 'Save card (PNG)' }}
  </UiButton>
</template>

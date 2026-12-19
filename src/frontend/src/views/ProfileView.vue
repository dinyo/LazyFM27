<script setup lang="ts">
import UiButton from '../components/ui/UiButton.vue';
import UiIcon from '../components/ui/UiIcon.vue';
import { computed, ref } from 'vue';
import { state, saveShortlist } from '../stores/state';
import { getAge, isFree, preferredJobLabel, currentJobLabel } from '../lib/models';
import { minimumBidEstimate, minimumBidEstimateTitle } from '../lib/transferEstimate';
import { fmtDate, fmtMoney, fmtWage } from '../lib/format';
import CapaGauge from '../components/card/CapaGauge.vue';
import MetaPanel from '../components/card/MetaPanel.vue';
import AttrGrid from '../components/card/AttrGrid.vue';
import StaffPanel from '../components/card/StaffPanel.vue';
import DevHistory from '../components/card/DevHistory.vue';
import ClubName from '../components/ClubName.vue';
import { notify } from '../components/analysis/ToastHost.vue';

const p = computed(() => state.mode === 'profile' ? state.selected : null);
const copied = ref(false);
const isPlayer = computed(() => !!p.value?.attrs);
const bidEstimate = computed(() => minimumBidEstimate(p.value));
const wageSuffix = computed(() => (state.wagePer === 'm' ? '/mo' : state.wagePer === 'y' ? '/yr' : '/wk'));
const nation = computed(() => {
  const n = p.value?.nat ?? p.value?.nation ?? p.value?.nations;
  return Array.isArray(n) ? n.join(', ') : n || '–';
});
const shortlisted = computed(() => {
  const sl = state.shortlist as any;
  return sl instanceof Set ? sl.has(p.value?.id) : Array.isArray(sl) ? sl.includes(p.value?.id) : false;
});

function toggleShortlist() {
  if (!p.value) return;
  const sl = state.shortlist as any;
  const id = p.value.id;
  if (sl instanceof Set) sl.has(id) ? sl.delete(id) : sl.add(id);
  else if (Array.isArray(sl)) {
    const i = sl.indexOf(id);
    if (i >= 0) sl.splice(i, 1);
    else sl.push(id);
  }
  try {
    saveShortlist();
  } catch {
    /* storage unavailable */
  }
}

async function copyName(): Promise<void> {
  if (!p.value?.name) return;
  try {
    await navigator.clipboard.writeText(String(p.value.name));
    copied.value = true;
    notify('Name copied', 'success');
    window.setTimeout(() => (copied.value = false), 1500);
  } catch {
    copied.value = false;
    notify('Could not copy name', 'error');
  }
}

const flags = computed(() => {
  const x = p.value;
  if (!x) return [] as string[];
  const out: string[] = [];
  if (isFree(x)) out.push('Free agent');
  if (x.setForRelease) out.push('Released');
  if (x.listed) out.push('Transfer listed');
  if (x.loanListed) out.push('For loan');
  if (x.notForSale) out.push('Not for sale');
  return out;
});
</script>

<template>
  <div class="h-full overflow-y-auto p-5">
    <div v-if="!p" class="flex h-full items-center justify-center text-sm text-slate-500">
      Select a player or staff member to see the full profile.
    </div>

    <div v-else class="mx-auto max-w-5xl space-y-5 pb-10">
      <header class="space-y-2">
        <div class="flex flex-wrap items-center gap-3">
          <h2 class="text-2xl font-bold text-slate-100">{{ p.name }}</h2>
          <UiButton class="rounded border border-slate-600 px-2 py-1 text-xs text-slate-400 hover:text-slate-200" @click="copyName">
            {{ copied ? 'Copied' : 'Copy name' }}
          </UiButton>
          <UiButton
            v-if="isPlayer"
            class="rounded-md px-2 py-1 text-sm leading-none transition"
            :class="shortlisted ? '!text-yellow-300' : 'text-slate-600 hover:text-amber-300'"
            :title="shortlisted ? 'Remove from shortlist' : 'Add to shortlist'"
            :aria-pressed="shortlisted"
            @click="toggleShortlist"
          >
             <UiIcon :name="shortlisted ? 'star-filled' : 'star'" />
          </UiButton>
        </div>
        <div class="text-xs text-slate-400">
          {{ getAge(p) ?? '–' }} · {{ nation }} · <ClubName :player="p" />
          <span v-if="p.div"> · {{ p.div }}</span>
        </div>
        <div v-if="flags.length" class="flex flex-wrap gap-2">
          <span v-for="f in flags" :key="f" class="rounded-full border border-slate-600 px-2 py-0.5 text-xs text-slate-300">{{ f }}</span>
        </div>
      </header>

      <CapaGauge
        v-if="(isPlayer || p.ca != null || p.pa != null)"
        :ca="p.ca"
        :pa="p.pa"
        :hidden="state.hideCapa"
        :population="isPlayer ? 'players' : 'staff'"
      />

      <section class="grid grid-cols-2 gap-x-6 gap-y-1.5 rounded-lg border border-slate-700/60 bg-slate-800/30 p-3 text-xs sm:grid-cols-3">
        <template v-if="isPlayer">
          <div><span class="text-slate-400">Position</span> <span class="text-slate-200">{{ p.pos || '–' }}</span></div>
          <div><span class="text-slate-400">Foot</span> <span class="text-slate-200">{{ p.foot || '–' }}</span></div>
        </template>
        <template v-else>
          <div><span class="text-slate-400">Preferred job</span> <span class="text-slate-200">{{ preferredJobLabel(p) || '–' }}</span></div>
          <div v-if="currentJobLabel(p)"><span class="text-slate-400">Current role</span> <span class="text-slate-200">{{ currentJobLabel(p) }}</span></div>
        </template>
        <div><span class="text-slate-400">Est. value</span> <span class="text-slate-200">{{ fmtMoney(p.value) }}</span></div>
        <div v-if="p.fee != null"><span class="text-slate-400">Asking price</span> <span class="text-slate-200">{{ fmtMoney(p.fee) }}</span></div>
        <div v-if="isPlayer" :title="minimumBidEstimateTitle(p)">
          <span class="text-slate-400">Min bid</span>
          <span class="text-slate-200">{{ fmtMoney(bidEstimate?.amount) }}</span>
          <span class="block text-[10px] text-slate-500">
            {{ bidEstimate?.basis === 'askingPrice' ? 'Listed asking price' : bidEstimate ? 'Market value guide' : 'No estimate' }}
          </span>
        </div>
        <div><span class="text-slate-400">Wage</span> <span class="text-slate-200">{{ fmtWage(p.wage) }} <span class="text-slate-500">{{ p.wage > 0 ? wageSuffix : '' }}</span></span></div>
        <div v-if="p.worldRep"><span class="text-slate-400">Reputation</span> <span class="text-slate-200">{{ p.worldRep }}</span></div>
        <div><span class="text-slate-400">Contract</span> <span class="text-slate-200">{{ fmtDate(p.expires) || '–' }}</span></div>
        <div v-if="p.ownerClub && p.ownerClub !== p.club"><span class="text-slate-400">Owner</span> <span class="text-slate-200">{{ p.ownerClub }}</span></div>
        <div v-if="p.height"><span class="text-slate-400">Height</span> <span class="text-slate-200">{{ p.height }} cm</span></div>
      </section>
      <p v-if="isPlayer" class="text-[11px] text-slate-500">
        Estimate only; FM does not expose the AI's exact minimum acceptance before an offer.
      </p>

      <MetaPanel v-if="isPlayer && !state.hideMeta && p.attrs" :player="p" />
      <StaffPanel v-if="!isPlayer" :player="p" />
      <AttrGrid v-if="isPlayer" :player="p" />
      <DevHistory v-if="isPlayer" :player="p" />
    </div>
  </div>
</template>

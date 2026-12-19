<script setup lang="ts">
import UiButton from './ui/UiButton.vue';
import UiIcon from './ui/UiIcon.vue';
// Compact right-hand preview panel for a selected player or staff member.
// Heavy rendering is delegated to the existing card components.
import { computed, watch } from 'vue';
import { state, saveShortlist } from '../stores/state';
import {
  clubLabel,
  currentJobLabel,
  divisionLabel,
  footLabel,
  getAge,
  isEu,
  isFree,
  natsLabel,
  positionLabel,
  preferredJobLabel,
  statusFlags,
  applyDomainResults,
} from '../lib/models';
import { fmtDate, fmtMoney, fmtWage, wageSuffix } from '../lib/format';
import CapaGauge from './card/CapaGauge.vue';
import MetaPanel from './card/MetaPanel.vue';
import AttrGrid from './card/AttrGrid.vue';
import StaffPanel from './card/StaffPanel.vue';
import DevHistory from './card/DevHistory.vue';
import PlayerCardButton from './card/PlayerCardButton.vue';

const props = defineProps<{ player: any }>();

const emit = defineEmits<{
  (e: 'close'): void;
}>();

const isPlayer = computed(() => !!props.player?.attrs);
const shortlisted = computed(() => state.shortlist.has(Number(props.player?.id)));
const inCompare = computed(() => state.compare.includes(Number(props.player?.id)));
const flags = computed(() => statusFlags(props.player));

watch(() => props.player?.id, async (id) => {
  if (id == null || window.api?.host !== 'wails' || !window.api.playerDomainDetails) return;
  if (props.player?._domain?.detailsReady) return;
  try {
    const results = await window.api.playerDomainDetails([id]);
    if (String(props.player?.id) !== String(id)) return;
    applyDomainResults(results);
    if (String(state.selected?.id) === String(id)) {
      state.selected = {
        ...state.selected,
        _domain: { ...state.selected?._domain },
      };
    }
  } catch {
    // The lightweight preview still works if optional detail calculations fail.
  }
}, { immediate: true });

function toggleShortlist(): void {
  const id = Number(props.player?.id);
  if (!Number.isSafeInteger(id)) return;
  if (state.shortlist.has(id)) state.shortlist.delete(id);
  else state.shortlist.add(id);
  try {
    saveShortlist();
  } catch {
    /* storage unavailable */
  }
}

async function copyName(): Promise<void> {
  try {
    await navigator.clipboard.writeText(String(props.player?.name ?? ''));
  } catch {
    /* clipboard unavailable */
  }
}

function toggleCompare(): void {
  if (!isPlayer.value) return;
  const id = Number(props.player?.id);
  if (!Number.isSafeInteger(id)) return;
  const index = state.compare.indexOf(id);
  if (index >= 0) state.compare.splice(index, 1);
  else state.compare.push(id);
}
</script>

<template>
  <aside class="flex w-[440px] min-w-0 shrink-0 flex-col overflow-hidden border-l border-slate-700 bg-slate-900 text-slate-200">
    <div class="min-h-0 flex-1 overflow-y-auto px-3.5 pb-5 pt-3 text-xs">
      <header class="mb-2">
        <div class="flex items-start gap-2">
          <h2 class="min-w-0 flex-1 truncate text-lg font-bold leading-tight text-slate-100">{{ player?.name }}</h2>
          <div class="flex shrink-0 items-center gap-1">
          <UiButton
            v-if="isPlayer"
            type="button"
            variant="ghost"
            class="h-7 w-7 p-0 text-lg text-slate-600 hover:text-amber-300"
            :class="shortlisted ? 'text-amber-300' : ''"
            :title="shortlisted ? 'Remove from shortlist' : 'Add to shortlist'"
            :aria-pressed="shortlisted"
            @click="toggleShortlist"
          >
             <UiIcon :name="shortlisted ? 'star-filled' : 'star'" />
          </UiButton>
          <UiButton
            type="button"
            variant="ghost"
            class="h-7 w-7 p-0 text-slate-500 hover:text-slate-200"
            title="Copy name"
            @click="copyName"
          >
             <UiIcon name="copy" />
          </UiButton>
          <UiButton
            v-if="isPlayer"
            type="button"
            variant="ghost"
            class="h-7 w-7 p-0 text-slate-500 hover:text-slate-200"
            :class="inCompare ? 'text-sky-400' : ''"
            :title="inCompare ? 'Remove from comparison' : 'Add to comparison'"
            :aria-pressed="inCompare"
            @click="toggleCompare"
          >
             <UiIcon name="arrows-exchange" />
          </UiButton>
          <PlayerCardButton v-if="isPlayer && player?.attrs" :player="player" compact />
          <UiButton
            type="button"
            variant="ghost"
            class="ml-0.5 h-7 w-6 p-0 text-slate-500 hover:text-slate-200"
            title="Close"
            @click="emit('close')"
          >
             <UiIcon name="x" />
          </UiButton>
          </div>
        </div>

        <div class="mt-1 text-xs leading-snug text-slate-500">
          {{ getAge(player) ?? '–' }} · {{ natsLabel(player) }}
          <span v-if="isEu(player)" class="text-emerald-400"> · EU</span>
          · {{ clubLabel(player) }}
          <span v-if="divisionLabel(player)" class="text-slate-500"> · {{ divisionLabel(player) }}</span>
        </div>
      </header>

       <CapaGauge
         v-if="isPlayer || player?.ca != null || player?.pa != null"
         :ca="player?.ca"
         :pa="player?.pa"
         :hidden="state.hideCapa"
         :population="isPlayer ? 'players' : 'staff'"
       />

        <section v-if="isPlayer" class="my-2 grid grid-cols-2 gap-x-4 leading-snug">
         <div class="min-w-0">
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Position</span><strong class="truncate font-normal text-slate-200">{{ positionLabel(player) }}</strong></div>
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">FM value</span><strong class="truncate font-normal text-slate-200">{{ fmtMoney(player?.value) }}</strong></div>
           <div v-if="player?.worldRep" class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Reputation</span><strong class="truncate font-normal text-slate-200">{{ player?.worldRep }}</strong></div>
          </div>
         <div class="min-w-0">
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Foot</span><strong class="truncate font-normal text-slate-200">{{ footLabel(player) }}</strong></div>
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Wage</span><strong class="truncate font-normal text-slate-200">{{ fmtWage(player?.wage) }}<small v-if="player?.wage > 0" class="ml-1 text-xs text-slate-500">{{ wageSuffix() }}</small></strong></div>
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Contract until</span><strong class="truncate font-normal text-slate-200">{{ fmtDate(player?.expires) }}</strong></div>
          </div>
        </section>
        <MetaPanel v-if="isPlayer && !state.hideMeta && player?.attrs" :player="player" compact />

       <section v-else class="my-2.5 grid grid-cols-2 gap-x-6 leading-snug">
         <div class="min-w-0">
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Preferred job</span><strong class="truncate font-normal text-slate-200">{{ preferredJobLabel(player) || '–' }}</strong></div>
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">FM value</span><strong class="truncate font-normal text-slate-200">{{ fmtMoney(player?.value) }}</strong></div>
         </div>
         <div class="min-w-0">
           <div v-if="currentJobLabel(player)" class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Current role</span><strong class="truncate font-normal text-slate-200">{{ currentJobLabel(player) }}</strong></div>
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Wage</span><strong class="truncate font-normal text-slate-200">{{ fmtWage(player?.wage) }}<small v-if="player?.wage > 0" class="ml-1 text-xs text-slate-500">{{ wageSuffix() }}</small></strong></div>
           <div class="flex min-h-5 items-baseline gap-1.5 whitespace-nowrap"><span class="text-slate-500">Contract until</span><strong class="truncate font-normal text-slate-200">{{ fmtDate(player?.expires) }}</strong></div>
         </div>
       </section>

       <div v-if="flags.length || (isPlayer && isFree(player))" class="my-2.5 flex flex-wrap gap-1">
         <span v-for="f in flags" :key="f" class="rounded border border-slate-700 bg-slate-800 px-2 py-1 text-xs text-slate-200" :class="f === 'Free' ? '' : 'border-emerald-500 text-amber-300'">{{ f }}</span>
         <span v-if="isPlayer && isFree(player)" class="rounded border border-emerald-500 px-2 py-1 text-xs text-emerald-400">Available</span>
       </div>

       <StaffPanel v-if="!isPlayer" :player="player" />
      <DevHistory v-if="isPlayer" :player="player" />
      <AttrGrid v-if="isPlayer" :player="player" />
    </div>
  </aside>
</template>

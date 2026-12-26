<script setup lang="ts">
import { onBeforeUnmount, onDeactivated, ref, watch } from 'vue';
import { applyFilters, state } from '../stores/state';
import UiButton from './ui/UiButton.vue';

const props = defineProps<{ selectedIds: Set<number> }>();
const progress = ref('');
const error = ref('');
let confirmed = false;
let stopped = false;

function stop() {
  stopped = true;
  if (progress.value) progress.value = 'Stopping…';
}
onBeforeUnmount(stop);
onDeactivated(stop);
watch(() => [state.allPlayers, state.dumpStamp], stop);
watch(() => props.selectedIds, () => { error.value = ''; });

async function check() {
  if (progress.value || !props.selectedIds.size) return;
  if (window.api.host === 'wails' && !confirmed) {
    if (!window.confirm('Experimental: this calls FM directly and may crash the game. Save and pause FM first. Continue?')) return;
    confirmed = true;
  }
  const ids = [...props.selectedIds];
  const club = state.meta.myClub;
  stopped = false;
  error.value = '';
  try {
    for (let i = 0; i < ids.length; i += 4) {
      const batch = ids.slice(i, i + 4);
      progress.value = `Checking ${i + batch.length}/${ids.length}…`;
      for (const id of batch) state.interestTrials.delete(id);
      const rows = await window.api.checkInterest(batch, club).catch(e => {
        const message = String(e);
        if (batch.length !== 1) throw e;
        const own = message.includes('Player already at this club');
        if (!own && !/Expected one player and one linked manager, found \d+ and 1\./.test(message)) throw e;
        const status = own ? 'Already at club' : 'Unavailable: player not uniquely identified in this save';
        return { [batch[0]]: { transfer: status, loan: status } };
      });
      if (stopped || state.meta.myClub !== club) break;
      for (const id of batch) state.interestTrials.set(id, rows[id]);
    }
  } catch (e) {
    if (!stopped) error.value = String(e).replace(/^.*?Error: /g, '');
  } finally {
    progress.value = '';
    const f = state.filters;
    if (f.gameInterest || f.interestInTransfer || f.interestInLoan) applyFilters();
  }
}
</script>

<template>
  <UiButton v-if="selectedIds.size || progress" :disabled="!!progress" :loading="!!progress" @click="check">
    {{ progress || 'Get Interest' }}
  </UiButton>
  <UiButton v-if="progress" @click="stop">Stop</UiButton>
  <span v-if="error" role="alert" class="text-rose-300">{{ error }}</span>
</template>

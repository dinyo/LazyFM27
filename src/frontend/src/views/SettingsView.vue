<script setup lang="ts">
import UiButton from '../components/ui/UiButton.vue';
import UiInput from '../components/ui/UiInput.vue';
import UiIcon from '../components/ui/UiIcon.vue';
import UiSelect from '../components/ui/UiSelect.vue';
import { computed, onMounted, ref, watch } from 'vue';
import { Dialog } from '@vase-ui/vue/dialog';
import { Select } from '@vase-ui/vue/select';
import { Switch } from '@vase-ui/vue/switch';
import { Tooltip } from '@vase-ui/vue/tooltip';
import { state, applyFilters } from '../stores/state';
import PresetPanel from '../components/preset/PresetPanel.vue';
import { DEFAULT_FONT_SIZE, MAX_FONT_SIZE, MIN_FONT_SIZE, loadFontSize, saveFontSize } from '../lib/fontSize';
import pkg from '../../package.json';

const version = (pkg as { version?: string }).version || '1.0.0';
const persist = (key: string, value: string) => {
  try { localStorage.setItem(key, value); } catch { /* storage unavailable */ }
};
const fontSize = ref(String(loadFontSize()));
function commitFontSize(): void {
  fontSize.value = String(saveFontSize(fontSize.value));
}
const currency = computed({ get: () => state.cur, set: (v: string) => { state.cur = v; persist('fm27ms_cur', v); } });
const wagePer = computed({ get: () => state.wagePer, set: (v: string) => { state.wagePer = v; persist('fm27ms_wageper', v); } });
const hideCapa = computed({ get: () => state.hideCapa, set: (v: boolean) => { state.hideCapa = v; persist('fm27ms_hidecapa', v ? '1' : '0'); } });
const hideMeta = computed({ get: () => state.hideMeta, set: (v: boolean) => { state.hideMeta = v; persist('fm27ms_hidemeta', v ? '1' : '0'); } });
const genderPreference = computed({
  get: () => state.genderPreference,
  set: (value: 'both' | 'men' | 'women') => {
    state.genderPreference = value;
    persist('fm27ms_gender', value);
    applyFilters();
  },
});
const genderOptions = [
  { value: 'both', label: 'Both' },
  { value: 'men', label: 'Men only' },
  { value: 'women', label: 'Women only' },
];

const DB: Record<string, string> = { men: 'Men', women: 'Women', both: 'Both' };
const wailsHost = window.api?.host === 'wails';
const db = ref('men');
const dbReady = ref(false);
const dbNote = ref('');
onMounted(async () => {
  if (wailsHost) return;
  try {
    const c = await window.api.scanConfig();
    db.value = c?.db || 'men';
  } catch {
    dbNote.value = 'Database choice is unavailable right now.';
  }
  dbReady.value = true;
});
watch(db, async (v) => {
  if (!dbReady.value) return;
  try {
    await window.api.setScanConfig(v);
    dbNote.value = 'Saved. Applies to the next Scan game operation.';
  } catch {
    dbNote.value = 'Could not save the database choice.';
  }
});

const confirmOpen = ref(false);
const clearing = ref(false);
const clearNote = ref('');
async function clearAll() {
  clearing.value = true;
  clearNote.value = '';
  try {
    const r = await window.api.clearData();
    if (!r?.ok) throw new Error('The clear request was not accepted');
    clearNote.value = 'All local data was cleared. Reload the app to start fresh.';
    confirmOpen.value = false;
  } catch (e) {
    clearNote.value = `Could not clear data: ${e instanceof Error ? e.message : String(e)}`;
  } finally {
    clearing.value = false;
  }
}

const diag = ref('');
const diagBusy = ref(false);
async function runDiag() {
  diagBusy.value = true;
  try { diag.value = await window.api.diagnostics(); }
  catch (e) { diag.value = `Diagnostics unavailable: ${e instanceof Error ? e.message : String(e)}`; }
  finally { diagBusy.value = false; }
}
const summary = ref('');
onMounted(async () => {
  try {
    const [s, fm] = await Promise.all([window.api.status(), window.api.fmStatus()]);
    summary.value = `Data: ${s?.dataDir || 'unknown'} · Dump: ${s?.hasDump ? 'present' : 'none'} · FM27: ${fm?.running ? 'running' : 'not running'}`;
  } catch {
    summary.value = 'Application status is unavailable right now.';
  }
});
</script>

<template>
  <div class="h-full overflow-y-auto p-5">
    <div class="mx-auto max-w-3xl space-y-5 pb-10">
      <header>
        <h2 class="text-xl font-bold text-slate-100">Settings</h2>
        <p class="mt-1 text-xs text-slate-500">LazyFM27 v{{ version }} · Football Manager 27 only</p>
      </header>

      <section class="space-y-4 rounded-xl border border-slate-700/60 bg-slate-800/30 p-4">
        <h3 class="text-xs font-bold uppercase tracking-wider text-slate-400">Display</h3>
        <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <label class="flex items-center justify-between gap-3 text-xs text-slate-300">
            Currency
            <Select.Root v-model="currency" :items="{ '£': '£ GBP', '€': '€ EUR', $: '$ USD' }">
              <Select.Trigger class="w-32 rounded border border-slate-600 bg-slate-900 px-2 py-1 text-left text-xs text-slate-200">
                <Select.Value />
                <Select.Icon class="float-right text-slate-500"><UiIcon name="chevron-down" /></Select.Icon>
              </Select.Trigger>
              <Select.Portal>
                <Select.Positioner :side-offset="4">
                  <Select.Popup class="z-50 w-32 rounded-lg border border-slate-700 bg-slate-900 p-1 shadow-xl">
                    <Select.List>
                      <Select.Item v-for="(label, value) in { '£': '£ GBP', '€': '€ EUR', $: '$ USD' }" :key="value" :value="value" class="cursor-pointer rounded px-2 py-1 text-xs text-slate-300 outline-none data-highlighted:bg-sky-500/20">
                        <Select.ItemText>{{ label }}</Select.ItemText>
                      </Select.Item>
                    </Select.List>
                  </Select.Popup>
                </Select.Positioner>
              </Select.Portal>
            </Select.Root>
          </label>
          <label class="flex items-center justify-between gap-3 text-xs text-slate-300">
            Wage period
            <Select.Root v-model="wagePer" :items="{ w: 'Weekly', m: 'Monthly', y: 'Yearly' }">
              <Select.Trigger class="w-32 rounded border border-slate-600 bg-slate-900 px-2 py-1 text-left text-xs text-slate-200">
                <Select.Value />
                <Select.Icon class="float-right text-slate-500"><UiIcon name="chevron-down" /></Select.Icon>
              </Select.Trigger>
              <Select.Portal>
                <Select.Positioner :side-offset="4">
                  <Select.Popup class="z-50 w-32 rounded-lg border border-slate-700 bg-slate-900 p-1 shadow-xl">
                    <Select.List>
                      <Select.Item v-for="(label, value) in { w: 'Weekly', m: 'Monthly', y: 'Yearly' }" :key="value" :value="value" class="cursor-pointer rounded px-2 py-1 text-xs text-slate-300 outline-none data-highlighted:bg-sky-500/20">
                        <Select.ItemText>{{ label }}</Select.ItemText>
                      </Select.Item>
                    </Select.List>
                  </Select.Popup>
                </Select.Positioner>
              </Select.Portal>
            </Select.Root>
          </label>
          <label class="flex items-center justify-between gap-3 text-xs text-slate-300">
            Gender
            <UiSelect v-model="genderPreference" :options="genderOptions" aria-label="Gender preference" class="w-32" />
          </label>
          <label class="flex items-center justify-between gap-3 text-xs text-slate-300">
             Font size
             <span class="flex items-center gap-1">
                <UiInput
                 v-model="fontSize"
                 type="number"
                 :min="MIN_FONT_SIZE"
                 :max="MAX_FONT_SIZE"
                 step="1"
                 inputmode="numeric"
                 class="w-20 rounded border border-slate-600 bg-slate-900 px-2 py-1 text-right text-xs text-slate-200"
                 :placeholder="String(DEFAULT_FONT_SIZE)"
                 aria-label="Font size in pixels"
                 @change="commitFontSize"
                 @blur="commitFontSize"
               />
               <span class="text-slate-500">px</span>
             </span>
          </label>
          <label class="flex items-center justify-between gap-3 text-xs text-slate-300">
            Hide CA / PA
            <Switch v-model="hideCapa" class="h-4 w-8 accent-sky-400" aria-label="Hide CA and PA" />
          </label>
          <label class="flex items-center justify-between gap-3 text-xs text-slate-300">
            Hide meta score
            <Switch v-model="hideMeta" class="h-4 w-8 accent-sky-400" aria-label="Hide meta score" />
          </label>
        </div>
      </section>

      <section class="space-y-3 rounded-xl border border-slate-700/60 bg-slate-800/30 p-4">
        <h3 class="text-xs font-bold uppercase tracking-wider text-slate-400">Data source</h3>
          <label v-if="!wailsHost" class="flex items-center justify-between gap-3 text-xs text-slate-300">
           Database to scan
          <Select.Root v-model="db" :items="DB">
            <Select.Trigger class="w-32 rounded border border-slate-600 bg-slate-900 px-2 py-1 text-left text-xs text-slate-200">
              <Select.Value />
              <Select.Icon class="float-right text-slate-500"><UiIcon name="chevron-down" /></Select.Icon>
            </Select.Trigger>
            <Select.Portal>
              <Select.Positioner :side-offset="4">
                <Select.Popup class="z-50 w-32 rounded-lg border border-slate-700 bg-slate-900 p-1 shadow-xl">
                  <Select.List>
                    <Select.Item v-for="(label, value) in DB" :key="value" :value="value" class="cursor-pointer rounded px-2 py-1 text-xs text-slate-300 outline-none data-highlighted:bg-sky-500/20">
                      <Select.ItemText>{{ label }}</Select.ItemText>
                    </Select.Item>
                  </Select.List>
                </Select.Popup>
              </Select.Positioner>
              </Select.Portal>
            </Select.Root>
          </label>
           <p class="text-xs text-slate-500">{{ wailsHost ? 'The in-game scan currently includes both player databases.' : dbNote || 'Choose which database the next scan reads from the game.' }}</p>
          <p v-if="summary" class="text-xs text-slate-600">{{ summary }}</p>
      </section>

      <section class="rounded-xl border border-slate-700/60 bg-slate-800/30 p-4">
        <PresetPanel />
      </section>

      <section class="space-y-3 rounded-xl border border-slate-700/60 bg-slate-800/30 p-4">
        <h3 class="text-xs font-bold uppercase tracking-wider text-slate-400">Data &amp; diagnostics</h3>
        <div class="flex flex-wrap items-center gap-3">
          <UiButton class="rounded border border-rose-500/50 px-3 py-1.5 text-xs text-rose-300 hover:bg-rose-500/10" @click="confirmOpen = true">Clear all data</UiButton>
          <UiButton class="rounded border border-slate-600 px-3 py-1.5 text-xs text-slate-300 hover:border-sky-500 hover:text-sky-300" :loading="diagBusy" @click="runDiag">
            {{ diagBusy ? 'Running…' : 'Run diagnostics' }}
          </UiButton>
          <div class="flex items-center gap-1 text-xs text-slate-500">
            FMF files
            <Tooltip.Provider>
              <Tooltip.Root>
                <Tooltip.Trigger class="rounded-full border border-slate-600 px-1.5 text-xs">?</Tooltip.Trigger>
                <Tooltip.Portal>
                  <Tooltip.Positioner :side-offset="6">
                    <Tooltip.Popup class="z-50 max-w-[250px] rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-xs leading-relaxed text-slate-300 shadow-xl">
                      FMF shortlist bytes are unverified against the game. Import and export with care and keep a backup of any shortlist you care about.
                    </Tooltip.Popup>
                  </Tooltip.Positioner>
                </Tooltip.Portal>
              </Tooltip.Root>
            </Tooltip.Provider>
          </div>
        </div>
        <p v-if="clearNote" class="text-xs text-amber-300">{{ clearNote }}</p>
        <pre v-if="diag" class="max-h-72 overflow-auto whitespace-pre-wrap rounded-lg border border-slate-700 bg-slate-950 p-3 text-xs leading-relaxed text-slate-400">{{ diag }}</pre>
      </section>
    </div>

    <Dialog.Root v-model:open="confirmOpen">
      <Dialog.Portal>
        <Dialog.Backdrop class="fixed inset-0 z-40 bg-black/70" />
        <Dialog.Popup class="fixed left-1/2 top-1/2 z-50 w-[min(420px,92vw)] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-slate-700 bg-slate-900 p-5 shadow-2xl">
          <Dialog.Title class="text-sm font-bold text-slate-100">Clear all data?</Dialog.Title>
          <Dialog.Description class="mt-2 text-xs leading-relaxed text-slate-400">
            This removes the local snapshot, development history, and shortlist. Saved settings and presets stay in place. This cannot be undone.
          </Dialog.Description>
          <div class="mt-5 flex justify-end gap-2">
            <Dialog.Close class="rounded border border-slate-700 px-3 py-1.5 text-xs text-slate-400">Cancel</Dialog.Close>
            <UiButton class="rounded bg-rose-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-rose-500 disabled:opacity-50" :loading="clearing" @click="clearAll">
              {{ clearing ? 'Clearing…' : 'Clear all data' }}
            </UiButton>
          </div>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  </div>
</template>

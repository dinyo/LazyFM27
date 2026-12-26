<script setup lang="ts">
import UiButton from '../components/ui/UiButton.vue';
import UiInput from '../components/ui/UiInput.vue';
import UiIcon from '../components/ui/UiIcon.vue';
import UiSelect from '../components/ui/UiSelect.vue';
import { computed, onActivated, onMounted, ref, watch } from 'vue';
import { Dialog } from '@vase-ui/vue/dialog';
import { Select } from '@vase-ui/vue/select';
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
const nameSort = computed({
  get: () => state.nameSort,
  set: (value: string) => {
    state.nameSort = value === 'last' ? 'last' : 'first';
    persist('fm27ms_name_sort', state.nameSort);
    applyFilters();
  },
});
const nameSortOptions = [
  { value: 'first', label: 'First name' },
  { value: 'last', label: 'Last name (FM-style)' },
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
    try {
      localStorage.removeItem('fm27ms_shortlist');
    } catch {
      /* storage unavailable */
    }
    confirmOpen.value = false;
    window.location.reload();
  } catch (e) {
    clearNote.value = `Could not clear data: ${e instanceof Error ? e.message : String(e)}`;
  } finally {
    clearing.value = false;
  }
}

const dataDir = ref('');
const dumps = ref<LocalDump[]>([]);
const dataError = ref('');
const deleting = ref('');
async function refreshDumps() {
  if (!wailsHost) return;
  try {
    const [status, rows] = await Promise.all([window.api.status(), window.api.listDumps()]);
    dataDir.value = status.dataDir;
    dumps.value = rows;
    dataError.value = '';
  } catch (e) { dataError.value = String(e); }
}
onActivated(refreshDumps);
watch(() => state.meta.generated, refreshDumps);
async function openFolder() {
  try { await window.api.openDataFolder(); }
  catch (e) { dataError.value = String(e); }
}
async function deleteDump(row: LocalDump) {
  const current = row.name === 'snapshot.sqlite';
  const label = [row.manager, row.club, row.date, row.generated].filter(Boolean).join(' · ') || row.name;
  if (!window.confirm(`Delete local snapshot ${label}?\n${current ? 'The app will reload. ' : ''}Your FM save, shortlist and history will stay intact. This cannot be undone.`)) return;
  deleting.value = row.name;
  try {
    await window.api.deleteDump(row.name, row.stamp);
    if (current) window.location.reload();
    else await refreshDumps();
  } catch (e) {
    await refreshDumps();
    dataError.value = String(e);
  } finally {
    deleting.value = '';
  }
}
async function useDump(row: LocalDump) {
  if (row.name === 'snapshot.sqlite') return;
  const label = [row.manager, row.club, row.date].filter(Boolean).join(' · ') || row.name;
  if (!window.confirm(`Load local snapshot ${label} as the active career? The current snapshot will be kept in the list.`)) return;
  deleting.value = row.name;
  try {
    await window.api.useDump(row.name, row.stamp);
    window.location.reload();
  } catch (e) {
    await refreshDumps();
    dataError.value = String(e);
  } finally {
    deleting.value = '';
  }
}
</script>

<template>
  <div class="h-full overflow-y-auto p-5">
    <div class="mx-auto max-w-3xl space-y-5 pb-10">
      <header>
        <h2 class="text-xl font-bold text-slate-100">Settings</h2>
        <p class="mt-1 text-xs text-slate-500">LazyFM27 v{{ version }} · Football Manager 27 only</p>
      </header>
      <slot name="gameSetup" />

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
            <span>Name sorting<span class="mt-1 block text-[10px] text-slate-500">Last name uses the final word of the full name.</span></span>
            <UiSelect v-model="nameSort" :options="nameSortOptions" aria-label="Name sorting" class="w-44" />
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
        </div>
      </section>

      <section class="space-y-3 rounded-xl border border-slate-700/60 bg-slate-800/30 p-4">
        <div class="flex items-center justify-between gap-3">
          <h3 class="text-xs font-bold uppercase tracking-wider text-slate-400">Data source</h3>
          <UiButton v-if="wailsHost" @click="openFolder">Open folder</UiButton>
        </div>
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
        <template v-if="wailsHost">
          <p class="break-all text-xs text-slate-400">{{ dataDir }}</p>
          <p class="text-xs text-slate-400">One active career snapshot. Scanning another career replaces it; keep a copy from Open folder first if you need it later.</p>
          <div v-if="dumps.length" class="max-h-64 divide-y divide-slate-700 overflow-y-auto">
            <div v-for="row in dumps" :key="row.stamp" class="flex items-center gap-3 py-3 text-xs">
              <div class="min-w-0 flex-1">
                <p class="truncate text-slate-200">
                  {{ row.manager || 'Unknown manager' }} · {{ row.club || 'No club' }}
                  <span v-if="row.name === 'snapshot.sqlite'" class="ml-2 text-emerald-300">Current</span>
                </p>
                <p class="mt-1 text-slate-400" :title="row.name">Game date: {{ row.date || '—' }} · Scanned: {{ row.generated.replace('T', ' ') || '—' }} · {{ (row.size / 1048576).toFixed(1) }} MB</p>
              </div>
              <UiButton class="text-rose-300" :disabled="!!deleting || clearing" :loading="deleting === row.name" @click="deleteDump(row)">Delete</UiButton>
              <UiButton v-if="row.name !== 'snapshot.sqlite'" :disabled="!!deleting || clearing" @click="useDump(row)">Load</UiButton>
            </div>
          </div>
          <p v-else-if="!dataError" class="text-xs text-slate-400">No local snapshots.</p>
          <p v-if="dataError" role="alert" class="text-xs text-rose-300">{{ dataError }}</p>
        </template>
        <p v-else class="text-xs text-slate-500">{{ dbNote || 'Choose which database the next scan reads from the game.' }}</p>
      </section>

      <section class="space-y-3 rounded-xl border border-slate-700/60 bg-slate-800/30 p-4">
        <h3 class="text-xs font-bold uppercase tracking-wider text-slate-400">Growth tracking</h3>
        <p class="text-xs text-slate-300">Save file: <span class="font-semibold text-emerald-300">{{ state.meta.saveName || 'Not captured yet' }}</span></p>
        <p class="text-xs leading-relaxed text-slate-400">
          Growth history is separated automatically by the active save filename. Only player history points are kept; each scan still replaces the single active dump.
          If it is not shown after a scan, load your career in FM and scan again. Until then, history falls back to the manager name.
        </p>
      </section>

      <section class="rounded-xl border border-slate-700/60 bg-slate-800/30 p-4">
        <PresetPanel />
      </section>

      <details class="space-y-3 rounded-xl border border-slate-700/60 bg-slate-800/30 p-4">
        <summary class="cursor-pointer text-xs font-bold uppercase tracking-wider text-slate-400">Advanced</summary>
        <div class="flex flex-wrap items-center gap-3">
          <UiButton class="rounded bg-rose-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-rose-500" @click="confirmOpen = true">Clear all data</UiButton>
        </div>
        <p v-if="clearNote" class="text-xs text-amber-300">{{ clearNote }}</p>
      </details>
    </div>

    <Dialog.Root v-model:open="confirmOpen">
      <Dialog.Portal>
        <Dialog.Backdrop class="fixed inset-0 z-40 bg-black/70" />
        <Dialog.Popup class="fixed left-1/2 top-1/2 z-50 w-[min(420px,92vw)] -translate-x-1/2 -translate-y-1/2 rounded-xl border border-slate-700 bg-slate-900 p-5 shadow-2xl">
          <Dialog.Title class="text-sm font-bold text-slate-100">Clear all data?</Dialog.Title>
          <Dialog.Description class="mt-2 text-xs leading-relaxed text-slate-400">
            This removes all local snapshots, development history, diagnostics and the local shortlist. FM saves and presets stay in place. This cannot be undone.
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

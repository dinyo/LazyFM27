<script setup lang="ts">
import { version } from '../package.json';
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router';
import { state, loadDump } from './stores/state';
import { fmtDate } from './lib/format';
import { loadFontSize } from './lib/fontSize';
import ToastHost from './components/analysis/ToastHost.vue';
import UiButton from './components/ui/UiButton.vue';
import UiIcon from './components/ui/UiIcon.vue';
import { pendingOperations } from './lib/activity';

loadFontSize();

const nav = [
  { mode: 'players', label: 'Players', icon: 'users' },
  { mode: 'shortlist', label: 'Shortlist', icon: 'star' },
  { mode: 'myplayer', label: 'My Player', icon: 'user' },
  { mode: 'analysis', label: 'Analysis', icon: 'chart-dots-3' },
  { mode: 'bestxi', label: 'Tactic', icon: 'trophy' },
  { mode: 'staff', label: 'Staff', icon: 'briefcase' },
  { mode: 'clubs', label: 'Clubs', icon: 'building-stadium' },
  { mode: 'settings', label: 'Settings', icon: 'settings' },
];

const route = useRoute();
const router = useRouter();
const routeModes = new Set(nav.map((item) => item.mode).concat('profile'));

watch(
  () => route.name,
  (name) => {
    if (typeof name === 'string' && routeModes.has(name)) state.mode = name;
  },
  { immediate: true },
);

watch(
  () => state.mode,
  (mode) => {
    if (routeModes.has(mode) && route.name !== mode) void router.push({ name: mode });
  },
);

const status = ref<{ dataDir: string; hasDump: boolean; dumpSize: number | null; reader: DumpStatus | null } | null>(null);
const busy = ref(false);
const busyAction = ref<'scan' | 'reload' | null>(null);
const error = ref('');
const scanDialog = ref(false);
const progressKind = ref<'scan' | 'load'>('scan');
const scanStatus = ref<DumpStatus | null>(null);
const scanElapsed = ref(0);
const scanProgress = computed(() => {
  const value = scanStatus.value?.progress;
  return typeof value === 'number' ? Math.max(0, Math.min(100, Math.round(value * 100))) : 0;
});
const scanUiProgress = computed(() => state.loading
  ? Math.round(Math.max(0, Math.min(1, state.loadProgress)) * 100)
  : scanProgress.value);
const progressIndeterminate = computed(
  () => state.loading && state.loadPhase === 'Parsing and calculating snapshot',
);
const progressLabel = computed(() => progressIndeterminate.value ? 'Working…' : `${scanUiProgress.value}%`);
const scanPhase = computed(() => {
  if (state.loading) return state.loadPhase;
  if (progressKind.value === 'load') return 'Reading saved snapshot';
  return scanStatus.value?.phase || 'Starting scan…';
});
const progressTitle = computed(() => progressKind.value === 'load'
  ? 'Loading saved snapshot'
  : 'Scanning Football Manager');
const scanCounts = computed(() => `${scanStatus.value?.players || 0} players · ${scanStatus.value?.staff || 0} staff found.`);
const installer = ref(false);
const wailsHost = window.api?.host === 'wails';
const holiday = window.api?.holiday;
const setup = ref<HolidayDashboard>();
const ready = computed(() => !wailsHost || setup.value?.ready === true);
const configuring = ref(false);
const setupError = ref('');
async function installDLL() {
  await checkSetup(async () => {
    if (!setup.value?.folder && !await holiday.browse()) return null;
    return holiday.installPlugin();
  });
}
let timer: ReturnType<typeof setInterval>;
let progressTimer: ReturnType<typeof setInterval> | undefined;
let revision = 0;
let setupChecking = false;
let startupSnapshotStarted = false;
async function checkSetup(action?: () => Promise<string | null>) {
  if (configuring.value || (!action && setupChecking)) return;
  setupChecking = true;
  const request = ++revision;
  if (action) {
    configuring.value = true;
    setupError.value = '';
  }
  try {
    if (action) await action();
    const next = await window.api.holiday.dashboard();
    if (request === revision) {
      const unlocked = !ready.value && next.ready;
      setup.value = next;
      if (unlocked) {
        setupError.value = '';
        await router.replace({ name: 'holiday' });
        await loadStartupSnapshot();
      }
    }
  } catch (e) {
    if (request === revision) {
      if (!action) setup.value = undefined;
      setupError.value = String(e);
    }
  } finally {
    setupChecking = false;
    if (action) configuring.value = false;
  }
}

async function loadStartupSnapshot() {
  if (startupSnapshotStarted || !ready.value) return;
  startupSnapshotStarted = true;
  await refreshStatus();
  if (status.value?.hasDump) {
    busy.value = true;
    try {
      await loadSavedSnapshot(false, false);
    } finally {
      busy.value = false;
    }
  }
}
onUnmounted(() => {
  clearInterval(timer);
  if (progressTimer) clearInterval(progressTimer);
});

function showProgress(kind: 'scan' | 'load') {
  progressKind.value = kind;
  scanDialog.value = true;
  scanElapsed.value = 0;
  const startedAt = Date.now();
  if (progressTimer) clearInterval(progressTimer);
  progressTimer = setInterval(() => {
    scanElapsed.value = Math.floor((Date.now() - startedAt) / 1000);
  }, 1000);
}

function hideProgress() {
  scanDialog.value = false;
  if (progressTimer) {
    clearInterval(progressTimer);
    progressTimer = undefined;
  }
}

function formatSize(bytes: number | null): string {
  if (bytes == null) return '?';
  if (bytes >= 1048576) return `${(bytes / 1048576).toFixed(1)} MB`;
  return `${Math.round(bytes / 1024)} KB`;
}

function setMode(mode: string) {
  state.mode = mode as typeof state.mode;
}

(window as unknown as { showDetail?: (player: any) => void }).showDetail = (player: any) => {
  state.selected = player;
  state.mode = 'profile';
};

async function refreshStatus() {
  if (!window.api?.status) return;
  try {
    status.value = await window.api.status();
  } catch (e) {
    error.value = String(e);
  }
}

async function scanGame() {
  if (busy.value) return;
  busy.value = true;
  busyAction.value = 'scan';
  showProgress('scan');
  scanStatus.value = { state: 'scanning', phase: 'Connecting to Football Manager', progress: 0 };
  error.value = '';
  await nextTick();
  try {
    if (!state.dataReady && window.api?.setDomainPreset && window.__lazyfmDomainPreset) {
      // No snapshot is loaded yet; this only records the active preset for the
      // scan. With an existing snapshot PrepareSnapshot already did it, and
      // re-applying would needlessly rewrite the whole SQLite database first.
      await window.api.setDomainPreset(window.__lazyfmDomainPreset);
    }
    const r = await window.api.scanGame();
    if (!r?.started) {
      await refreshStatus();
      error.value = status.value?.reader?.error || 'A scan is already running. Wait for it to finish.';
      scanDialog.value = false;
      return;
    }
    while (true) {
      await refreshStatus();
      scanStatus.value = status.value?.reader ?? scanStatus.value;
      if (scanStatus.value?.state === 'done' || scanStatus.value?.state === 'error') break;
      await new Promise((resolve) => setTimeout(resolve, 750));
    }
    if (scanStatus.value?.state === 'error') {
      error.value = scanStatus.value.error || 'The scan failed.';
      return;
    }
    if (scanStatus.value?.state !== 'done') {
      error.value = 'The scan did not report a completed result.';
      return;
    }
    scanStatus.value = { ...scanStatus.value, phase: 'Loading snapshot into the app', progress: 0 };
    if (!(await loadDump(true))) {
      error.value = state.loadError || 'The dump could not be loaded.';
    }
    await refreshStatus();
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e);
  } finally {
    hideProgress();
    busy.value = false;
    busyAction.value = null;
  }
}

async function loadSavedSnapshot(
  force: boolean,
  recordHistory: boolean,
  fallback = 'Could not load the saved dump.',
) {
  showProgress('load');
  await nextTick();
  try {
    if (!(await loadDump(force, recordHistory))) {
      error.value = state.loadError || fallback;
    }
  } catch (e) {
    error.value = e instanceof Error ? e.message : String(e);
  } finally {
    hideProgress();
  }
}

async function reloadDump() {
  if (busy.value) return;
  busy.value = true;
  busyAction.value = 'reload';
  error.value = '';
  try {
    await loadSavedSnapshot(true, false, 'Could not reload the local dump.');
  } finally {
    busy.value = false;
    busyAction.value = null;
  }
}

onMounted(async () => {
  if (wailsHost) {
    await checkSetup();
    timer = setInterval(() => {
      // Setup checks inspect the game process and plugin on disk. Once ready,
      // only refresh where that information is visible, not behind every tab.
      if (!document.hidden && (!ready.value || route.name === 'settings' || route.name === 'holiday')) {
        void checkSetup();
      }
    }, 3000);
    await loadStartupSnapshot();
    return;
  }
  const legacy = await window.api?.holiday.dashboard().catch(() => null);
  if (legacy?.installer) {
    installer.value = true;
    await router.replace({ name: 'holiday' });
    return;
  }
  await refreshStatus();
  // Startup is deliberately read-only: show the last completed dump, never
  // start a memory scan against Football Manager. A scan only starts after the
  // user presses "Scan game".
  if (status.value?.hasDump) {
    busy.value = true;
    try {
      await loadSavedSnapshot(false, false);
    } finally {
      busy.value = false;
    }
  }
});
</script>

<template>
  <ToastHost>
    <div v-if="pendingOperations" role="status" aria-live="polite" class="fixed bottom-4 right-4 z-[100] flex items-center gap-2 rounded-lg border border-slate-600 bg-slate-900 px-4 py-3 text-xs text-slate-200 shadow-xl">
      <UiIcon name="loader-2" class="animate-spin" /> Working…
    </div>
    <div class="workspace flex h-full min-h-0 flex-col font-sans text-slate-200">
      <header class="workspace-header flex flex-col border-b border-slate-800">
        <div class="flex flex-wrap items-center gap-3 px-5 py-3">
          <div class="mr-3 flex shrink-0 items-center gap-3">
            <img src="/lazyfm.png" alt="" class="size-10 rounded-xl" />
            <div class="grid leading-tight">
              <span class="text-base font-bold tracking-tight text-slate-50">{{ installer ? 'BepInEx Installer' : 'LazyFM27' }}</span>
              <span v-if="!installer" class="text-[10px] text-slate-400">ver {{ version }}</span>
            </div>
          </div>
          <template v-if="wailsHost && !ready && (setup || setupError)">
            <input aria-label="Game folder" readonly :title="setup?.folder ?? ''" :value="setup?.folder ?? ''" placeholder="Select the folder containing fm.exe" class="min-w-48 flex-1 rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-xs" />
            <UiButton :disabled="configuring || busy" @click="checkSetup(holiday.browse)">Browse…</UiButton>
            <span role="status" class="text-xs font-semibold" :class="ready ? 'text-emerald-300' : 'text-amber-300'">{{ setup?.dllStatus ?? 'Checking DLL…' }}</span>
            <UiButton variant="primary" :loading="configuring" :disabled="busy || ready" @click="installDLL">{{ ready ? 'DLL installed' : setup?.updateAvailable ? 'Update DLL' : 'Install DLL' }}</UiButton>
          </template>
          <template v-if="ready && !installer && route.name !== 'holiday'">
           <UiButton
             variant="primary"
             size="md"
              :loading="busyAction === 'scan'"
              :disabled="busy"
              title="Scan the loaded career through BepInEx and save a new local snapshot"
              @click="scanGame"
            >
               {{ busyAction === 'scan' ? 'Scanning…' : 'Scan game' }}
            </UiButton>
           <UiButton
             :loading="busyAction === 'reload'"
             :disabled="busy"
             title="Reload the saved local snapshot without scanning Football Manager"
             aria-label="Reload local data without scanning Football Manager"
             @click="reloadDump"
           >
             <UiIcon name="refresh" />
             {{ busyAction === 'reload' ? 'Loading…' : 'Reload local data' }}
          </UiButton>

          <div class="flex flex-wrap items-center gap-3 border-l border-slate-700 pl-3">
            <div class="max-w-xs truncate whitespace-nowrap text-xs">
                <template v-if="state.meta.manager">
                  <span class="text-slate-200">{{ state.meta.manager }}</span>
                  <span v-if="state.meta.myClub" class="text-slate-400"> · {{ state.meta.myClub }}</span>
                </template>
                <span v-else class="text-slate-500">No manager</span>
            </div>
            <div class="whitespace-nowrap text-xs text-slate-300">
              {{ state.playerCount || state.players.length }} players · {{ state.staffCount || state.staff.length }} staff
            </div>
            <div class="whitespace-nowrap text-xs">
              <span class="text-slate-500">Date</span>
              <span class="ml-1 text-slate-200">{{ fmtDate(state.meta.gameDate) }}</span>
            </div>
          </div>

          <div class="ml-auto min-w-0 max-w-full truncate whitespace-nowrap text-xs">
            <span v-if="error" class="text-red-400">{{ error }}</span>
            <span v-else-if="status" class="text-slate-400">
              {{ status.hasDump ? `Snapshot ready · ${formatSize(status.dumpSize)}` : 'No snapshot loaded' }}
              <span v-if="status.reader?.state" class="opacity-60"> · reader: {{ status.reader.state }}</span>
            </span>
            <span v-else class="text-slate-400">Checking data…</span>
          </div>
          </template>
        </div>

        <p v-if="setupError" role="alert" class="px-5 pb-3 text-sm text-red-300">{{ setupError }}</p>
        <nav v-if="ready && !installer" aria-label="Workspace" class="flex gap-1 overflow-x-auto px-4">
          <RouterLink
            v-for="item in nav"
            :key="item.mode"
            :to="{ name: item.mode }"
              class="workspace-tab inline-flex h-11 shrink-0 items-center justify-center gap-2 whitespace-nowrap border-b-2 px-3 text-xs font-medium leading-none transition-colors"
             :class="
               route.name !== 'holiday' && state.mode === item.mode
                 ? 'border-emerald-400 text-emerald-300'
                 : 'border-transparent text-slate-400 hover:bg-white/5 hover:text-slate-200'
             "
            @click="setMode(item.mode)"
          >
            <UiIcon :name="item.icon" :size="16" />
            <span>{{ item.mode === 'shortlist' ? `Shortlist (${state.shortlist.size})` : item.label }}</span>
          </RouterLink>
           <RouterLink
             :to="{ name: 'holiday' }"
            class="workspace-tab ml-auto inline-flex h-11 shrink-0 items-center justify-center gap-2 whitespace-nowrap border-b-2 px-3 text-xs font-semibold leading-none transition-colors"
            :class="route.name === 'holiday'
              ? 'border-emerald-400 text-emerald-300'
              : 'border-transparent text-slate-400 hover:bg-white/5 hover:text-slate-200'"
          >
            <UiIcon name="tool" :size="16" />
            <span>Game Tools</span>
          </RouterLink>
        </nav>
      </header>

      <main v-if="wailsHost && !setup && !setupError" class="m-auto p-8 text-sm text-slate-400" role="status">Checking game setup…</main>
      <main v-else-if="!ready" class="m-auto max-w-lg p-8 text-center">
        <h1 class="mb-3 text-xl font-semibold">Game setup required</h1>
        <p class="text-sm text-slate-400">{{ setup?.startupError || 'Choose the Football Manager 27 folder above. All features require a compatible LazyFM27 DLL.' }}</p>
      </main>
      <main v-else class="min-h-0 flex-1 overflow-auto p-5">
        <!-- Cache views so navigation never discards the current data/filter context. -->
        <RouterView v-slot="{ Component }">
          <KeepAlive>
            <component :is="Component">
              <template #gameSetup>
                <section v-if="wailsHost" class="space-y-3 rounded-xl border border-slate-700/60 bg-slate-800/30 p-4 text-xs">
                  <div class="flex items-center justify-between gap-3">
                    <h3 class="font-bold uppercase tracking-wider text-slate-400">Game &amp; plugin</h3>
                    <span class="text-emerald-300">{{ setup?.dllStatus }}</span>
                  </div>
                  <div class="flex items-center gap-2">
                    <input aria-label="Game folder" readonly :title="setup?.folder ?? ''" :value="setup?.folder ?? ''" class="min-w-0 flex-1 rounded-md border border-slate-700 bg-slate-950 px-3 py-2" />
                    <UiButton :disabled="configuring || busy" @click="checkSetup(holiday.browse)">Browse…</UiButton>
                  </div>
                  <p class="break-all text-slate-400">{{ setup?.dllPath }}</p>
                </section>
              </template>
            </component>
          </KeepAlive>
        </RouterView>
      </main>
    </div>
    <div v-if="scanDialog" class="fixed inset-0 z-[100] grid place-items-center bg-black/75 p-4" role="dialog" aria-modal="true" aria-labelledby="scan-dialog-title">
      <section class="w-full max-w-md rounded-xl border border-slate-700 bg-slate-900 p-6 shadow-2xl">
        <div class="flex items-center gap-3">
          <span class="size-5 animate-spin rounded-full border-2 border-slate-600 border-t-emerald-400" aria-hidden="true"></span>
          <h2 id="scan-dialog-title" class="text-base font-semibold text-slate-100">{{ progressTitle }}</h2>
        </div>
        <p class="mt-4 text-sm text-emerald-300">{{ scanPhase }}</p>
        <div
          class="mt-3 h-2 overflow-hidden rounded-full bg-slate-700"
          role="progressbar"
          :aria-valuenow="progressIndeterminate ? undefined : scanUiProgress"
          :aria-valuemin="progressIndeterminate ? undefined : 0"
          :aria-valuemax="progressIndeterminate ? undefined : 100"
          :aria-valuetext="progressIndeterminate ? 'Processing snapshot' : `${scanUiProgress}%`"
          :aria-label="`${progressTitle} progress`"
        >
          <div
            v-if="progressIndeterminate"
            class="snapshot-progress-indeterminate h-full w-1/3 rounded-full bg-emerald-400"
          ></div>
          <div
            v-else
            class="h-full rounded-full bg-emerald-400 transition-[width] duration-300"
            :style="{ width: `${scanUiProgress}%` }"
          ></div>
        </div>
        <div class="mt-2 flex justify-between text-xs tabular-nums text-slate-400">
          <span>{{ progressLabel }}</span>
          <span>{{ Math.floor(scanElapsed / 60) }}:{{ String(scanElapsed % 60).padStart(2, '0') }} elapsed</span>
        </div>
        <p v-if="progressKind === 'scan'" class="mt-4 text-xs text-slate-400">
          {{ scanCounts }} Keep the save loaded and avoid advancing time while scanning.
        </p>
        <p v-else class="mt-4 text-xs text-slate-400">
          Reading and calculating the local snapshot. Football Manager does not need to be open.
        </p>
      </section>
    </div>
  </ToastHost>
</template>

<script setup lang="ts">
import { onActivated, onDeactivated, ref } from 'vue';
import UiButton from '../components/ui/UiButton.vue';
import TrainingPlanner from '../components/TrainingPlanner.vue';

const holiday = window.api?.holiday;
const wails = window.api?.host === 'wails';
const dashboard = ref<HolidayDashboard>();
const busy = ref(false);
const message = ref('');
const error = ref('');
let timer: ReturnType<typeof setInterval>;
let revision = 0;

async function refresh() {
  if (busy.value) return;
  const request = ++revision;
  try {
    const value = await holiday.dashboard();
    if (request === revision) dashboard.value = value;
  } catch (e) {
    if (request === revision && !dashboard.value) error.value = String(e);
  }
}

async function act(action: () => Promise<string | null>) {
  if (busy.value) return;
  busy.value = true;
  revision++;
  message.value = '';
  error.value = '';
  try {
    message.value = await action() ?? '';
  } catch (e) {
    error.value = String(e);
  } finally {
    busy.value = false;
    await refresh();
  }
}

function toggleCredit(event: Event) {
  const input = event.target as HTMLInputElement;
  const enabled = input.checked;
  input.checked = dashboard.value?.credit ?? false;
  void act(() => holiday.setCredit(enabled));
}

function togglePressConferenceCredit(event: Event) {
  const input = event.target as HTMLInputElement;
  const enabled = input.checked;
  input.checked = dashboard.value?.pressConferenceCredit ?? false;
  void act(() => holiday.setPressConferenceCredit(enabled));
}

onActivated(() => {
  void refresh();
  timer = setInterval(refresh, 2000);
});
onDeactivated(() => clearInterval(timer));
</script>

<template>
  <section class="mx-auto max-w-4xl space-y-4">
    <section v-if="!wails" class="space-y-3 rounded-lg border border-slate-800 bg-slate-900 p-4">
      <h2 class="text-sm font-semibold">Game folder</h2>
      <div class="flex flex-wrap items-center gap-2">
        <input
          aria-label="Game folder"
          class="min-w-64 flex-1 rounded border border-slate-700 bg-slate-950 px-3 py-2 text-sm"
          :value="dashboard?.folder ?? ''"
          placeholder="Select the folder containing fm.exe"
          readonly
        />
        <UiButton :loading="busy" :disabled="!holiday" @click="act(holiday.browse)">Browse…</UiButton>
      </div>
    </section>

    <section v-if="!wails" class="space-y-3 rounded-lg border border-slate-800 bg-slate-900 p-4">
      <h2 class="text-sm font-semibold">Installation</h2>
      <dl class="grid grid-cols-[1fr_auto] gap-2 text-sm">
        <dt class="text-slate-400">Football Manager</dt>
        <dd>{{ dashboard ? (dashboard.running ? 'Running' : 'Not running') : 'Checking…' }}</dd>
        <template v-if="!wails">
        <dt class="text-slate-400">BepInEx IL2CPP</dt>
        <dd>{{ dashboard?.folder ? (dashboard.loaderInstalled ? 'Installed' : 'Not installed') : '—' }}</dd>
        <template v-if="!dashboard?.installer">
          <dt class="text-slate-400">Native Holiday proxy</dt>
          <dd>{{ dashboard?.installedVersion ?? (dashboard?.folder ? 'Not detected' : '—') }}{{ dashboard?.updateAvailable ? ' · Update available' : '' }}</dd>
        </template>
        </template>
        <template v-else>
          <dt class="text-slate-400">Holiday configuration</dt>
          <dd>{{ dashboard?.folder ? (dashboard.configFound ? 'Found' : 'Missing') : '—' }}</dd>
        </template>
      </dl>
      <p v-if="wails" class="text-xs text-slate-400">This app edits existing settings only. Plugin loading and match credit are unverified.</p>
      <div v-if="!wails" class="flex flex-wrap gap-2">
        <UiButton
          variant="primary"
          :loading="busy" :disabled="!dashboard?.folder || dashboard.running"
          @click="act(holiday.installLoader)"
        >{{ dashboard?.loaderInstalled ? 'Configure BepInEx' : 'Install BepInEx' }}</UiButton>
        <UiButton
          v-if="!dashboard?.installer"
          :loading="busy" :disabled="!dashboard?.folder || !dashboard.loaderInstalled || !dashboard.payloadAvailable"
          @click="act(holiday.installPlugin)"
        >{{ dashboard?.updateAvailable ? 'Update version.dll' : 'Install version.dll' }}</UiButton>
      </div>
      <p v-if="!wails && dashboard?.running" class="text-xs text-slate-400">Close FM27 before configuring BepInEx or replacing a DLL in use.</p>
      <p v-else-if="!wails && dashboard && !dashboard.payloadAvailable" class="text-xs text-amber-300">Keep the bundled installation files beside the application.</p>
    </section>

    <section v-if="!dashboard?.installer" class="space-y-2 rounded-lg border border-slate-800 bg-slate-900 p-4">
      <h2 class="text-sm font-semibold">Holiday matches</h2>
      <label class="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          class="accent-emerald-400"
          :checked="dashboard?.credit"
          :disabled="busy || !dashboard?.folder || (wails && !dashboard.ready)"
          @change="toggleCredit"
        />
        Count matches played during holiday
      </label>
      <p v-if="!wails" class="text-xs text-slate-400">Enabling credit turns off legacy automation and event suppression.</p>
    </section>

    <section v-if="!dashboard?.installer" class="space-y-2 rounded-lg border border-slate-800 bg-slate-900 p-4">
      <h2 class="text-sm font-semibold">Press conferences</h2>
      <label class="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          class="accent-emerald-400"
          :checked="dashboard?.pressConferenceCredit"
          :disabled="busy || !dashboard?.folder || (wails && !dashboard.ready)"
          @change="togglePressConferenceCredit"
        />
        Give the manager credit for assistant-led press conferences
      </label>
      <p v-if="!wails" class="text-xs text-slate-400">Applies whenever the assistant speaks: Send Assistant, Holiday, and automatic press conferences. Effects, history, and stats are treated as the manager's.</p>
    </section>

    <p v-if="error || dashboard?.startupError" role="alert" class="whitespace-pre-line text-sm text-red-400">{{ error || dashboard?.startupError }}</p>
    <p v-else-if="message" role="status" class="text-sm text-emerald-300">{{ message }}</p>
    <TrainingPlanner v-if="wails && !dashboard?.installer" />
  </section>
</template>

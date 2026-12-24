<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { defaultTrainingEnd, planTraining, type Squad } from '../lib/training';
import UiButton from './ui/UiButton.vue';

const fixtures = reactive<Record<Squad, string>>({'First Team': '', Reserve: '', Youth: ''});
const squad = ref<Squad>('First Team');
const start = ref('');
type Calendar = Awaited<ReturnType<typeof window.api.holiday.trainingFixtures>>;
const calendar = ref<Calendar>();
const loading = ref(false);
const error = ref('');
const result = ref('');
const applying = ref(false);
const end = ref('');
const progress = ref('');
function tomorrow(date: string) {
  return new Date(Date.parse(date + 'T00:00:00Z') + 86400000).toISOString().slice(0, 10);
}
const source = reactive<Record<Squad, number>>({'First Team': 0, Reserve: 0, Youth: 0});
const groups = {'First Team': 'first', Reserve: 'res', Youth: 'youth'};
const selected = computed(() => calendar.value?.teams.find(t => t.id === source[squad.value]));
function seasonEnd(team?: Calendar['teams'][number]) {
  return team ? defaultTrainingEnd(start.value, team.dates) : '';
}
watch(selected, team => {
  end.value = seasonEnd(team);
}, {flush: 'sync'});
const weekWarning = ref('');
async function readSeason() {
  weekWarning.value = '';
  await refresh();
  const live = calendar.value;
  if (!live || error.value) return;
  loading.value = true;
  let requested = false;
  try {
    for (const team of live.teams) {
      if (!Object.values(source).includes(team.id)) continue;
      const last = seasonEnd(team);
      if (!last) continue;
      for (let date = start.value; date <= last; date = tomorrow(date)) {
        if (team.days?.[date]) continue;
        requested = true;
        progress.value = `Loading training weeks for team ${team.id} through ${last}…`;
        try {
          await window.api.holiday.applyTraining({
            team: team.id, today: live.today, end: last, dates: team.dates, changes: []
          });
        } catch (e) {
          const profile = (Object.keys(source) as Squad[]).find(name => source[name] === team.id);
          weekWarning.value += `${profile ?? team.id}: ${String(e)} `;
          if (!String(e).includes('FM did not load ')) break;
        }
        break;
      }
    }
  } finally {
    // Newly visible match slots can also change the fixture list.
    if (requested) await refresh();
    progress.value = '';
    loading.value = false;
  }
}
async function refresh() {
  loading.value = true;
  error.value = '';
  try {
    const next = await window.api.holiday.trainingFixtures();
    for (const team of Object.keys(source) as Squad[]) {
      const candidates = next.teams.filter(t => t.group === groups[team]);
      if (!next.teams.some(t => t.id === source[team] && t.group === groups[team]))
        source[team] = candidates.length === 1 ? candidates[0].id : 0;
    }
    start.value = tomorrow(next.today);
    calendar.value = next;
  } catch (e) {
    error.value = String(e);
  } finally {
    loading.value = false;
  }
}
const seniorB = ref(false);
const preseason = ref(false);
const preview = computed(() => {
  if (loading.value || error.value) return {};
  if (calendar.value && !selected.value) return {error: 'Select the FM team for this training profile.'};
  if (selected.value && !end.value) return {error: 'Choose the last training date for this season.'};
  if (!start.value) return {error: 'Read fixtures from FM or choose the first training day.'};
  try {
    const dates = selected.value?.dates ?? fixtures[squad.value].split(/[\s,;]+/).filter(Boolean);
    return {days: planTraining(squad.value, start.value, dates, seniorB.value,
      selected.value ? selected.value.days ?? {} : undefined, end.value, preseason.value)};
  } catch (e) {
    return {error: String(e)};
  }
});
const changes = computed(() => preview.value.days?.flatMap(day => day.change ? [day.change] : []) ?? []);
const missing = computed(() => selected.value ? preview.value.days?.filter(day => !day.current).length ?? 0 : 0);
async function apply() {
  const team = selected.value;
  const live = calendar.value;
  if (!team || !live || (!changes.value.length && !missing.value) || applying.value) return;
  const plan = {team: team.id, today: live.today, end: end.value, dates: team.dates};
  applying.value = true;
  result.value = '';
  try {
    if (missing.value) {
      progress.value = 'Loading remaining training weeks from FM…';
      const {days} = await window.api.holiday.applyTraining({...plan, changes: []});
      if (!days) throw new Error('FM calendar unavailable. Refresh fixtures.');
      team.days = days;
      if (missing.value) throw new Error('FM did not retain all required weeks. Choose an earlier end date.');
    }
    progress.value = `Applying and verifying training through ${plan.end}…`;
    const {verified} = changes.value.length
      ? await window.api.holiday.applyTraining({...plan, changes: changes.value})
      : {verified: 0};
    if (verified == null) throw new Error('Missing verification from FM.');
    result.value = `${verified} session changes verified for team ${team.id} through ${plan.end}.`;
    await refresh();
    if (selected.value?.id === plan.team) end.value = plan.end;
  } catch (e) {
    const failure = String(e);
    await refresh();
    error.value = failure;
  } finally {
    applying.value = false;
    progress.value = '';
  }
}
</script>

<template>
  <section class="space-y-3 rounded-lg border border-slate-800 bg-slate-900 p-4 text-sm">
    <h2 class="font-semibold">Season training</h2>
    <p class="text-xs text-slate-400">FM-Arena · {{ squad === 'First Team' ? 'ZaZ 2.0' : squad === 'Youth' ? 'Troodon U18/U19' : seniorB ? 'Troodon Senior B' : 'Troodon U21/U23' }} · Weekly sessions only. Set intensity and individual focus in FM.</p>
    <p class="text-xs text-slate-400">Pause FM and finish any open edits. Refresh after fixture changes. Training defaults to 31 May or the last later fixture within 366 days. Check the end date before applying.</p>
    <fieldset :disabled="applying || loading" class="space-y-3">
    <div class="flex items-center gap-3">
      <UiButton :loading="loading" @click="readSeason">{{ calendar ? 'Refresh fixtures' : 'Read FM fixtures' }}</UiButton>
      <UiButton v-if="calendar || error" :disabled="loading" @click="calendar = undefined; error = ''">Manual dates</UiButton>
      <span v-if="calendar && !error">FM date: {{ calendar.today }}</span>
    </div>
    <p v-if="error" role="alert" class="text-amber-300">{{ error }}</p>
    <p v-if="calendar && weekWarning" role="alert" class="text-amber-300">{{ weekWarning }}</p>
    <div class="flex flex-wrap gap-2">
      <UiButton v-for="(_, team) in fixtures" :key="team" :variant="team === squad ? 'primary' : 'secondary'"
        @click="squad = team">{{ team }}</UiButton>
    </div>
    <label v-if="calendar" class="block">Fixture source
      <select v-model="source[squad]" class="ml-2 rounded bg-slate-800 p-1">
        <option :value="0" disabled>Choose FM team</option>
        <option v-for="team in calendar.teams" :key="team.id" :value="team.id">
          {{ team.kind === 0 ? 'First Team' : `Type ${team.kind}` }} · ID {{ team.id }} · {{ team.dates.find(d => d >= calendar!.today) ?? 'No upcoming match' }}
        </option>
      </select>
    </label>
    <label class="block">Start date
      <input v-model="start" :disabled="!!calendar" type="date" class="ml-2 rounded bg-slate-800 p-1" />
    </label>
    <label class="block">End date
      <input v-model="end" :min="start" type="date" class="ml-2 rounded bg-slate-800 p-1" />
      <span v-if="!calendar && !end" class="ml-2 text-xs text-slate-400">Defaults to 4 weeks</span>
    </label>
    <label v-if="squad === 'First Team'" class="block">
      <input v-model="preseason" type="checkbox" /> ZaZ Pre-Season for the first 4 weeks, then In-Season
    </label>
    <label v-if="squad === 'Reserve'" class="block">
      <input v-model="seniorB" type="checkbox" /> Senior B team (limited development sessions)
    </label>
    <label v-if="!calendar" class="block">{{ squad }} match dates
      <textarea v-model="fixtures[squad]" rows="2" placeholder="2027-01-03, 2027-01-07"
        class="mt-1 block w-full rounded border border-slate-700 bg-slate-950 p-2" />
    </label>
    <p v-if="!calendar" class="text-xs text-slate-400">Include friendlies and matches within three days of either end. Blank means no matches. Unused slots are Rest.</p>
    </fieldset>
    <div v-if="selected && !error" class="space-y-2">
      <UiButton variant="primary" :loading="applying" :disabled="(!changes.length && !missing) || loading" @click="apply">
        Apply {{ squad }} training · ID {{ selected.id }} · through {{ end }}
      </UiButton>
      <p v-if="progress" role="status">{{ progress }}</p>
      <p v-else class="text-xs text-slate-400">{{ changes.length }} days to change. <span v-if="missing">{{ missing }} more days will be loaded and planned before applying.</span></p>
      <p class="text-xs text-slate-400">Replaces future sessions from tomorrow. Keep FM paused until verification finishes. Changes already confirmed remain if FM stops accepting edits.</p>
    </div>
    <p v-if="result" role="status" class="text-emerald-300">{{ result }}</p>
    <p v-if="preview.error" role="alert" class="text-amber-300">{{ preview.error }}</p>
    <div v-else class="max-h-80 overflow-auto">
      <table class="w-full text-left text-xs">
          <thead class="sticky top-0 bg-slate-800"><tr><th class="p-2">Date</th><th v-if="selected">Current FM schedule</th><th>Suggested sessions</th></tr></thead>
        <tbody>
          <tr v-for="day in preview.days" :key="day.date" class="border-b border-slate-800">
            <td class="whitespace-nowrap p-2">{{ day.date }}</td>
            <td v-if="selected" class="pr-3 text-slate-400">{{ day.current?.join(' · ') ?? 'Training sessions not loaded (fixtures still included)' }}</td>
            <td :class="{'text-emerald-300': day.sessions[0] === 'Match'}">{{ day.sessions.join(' · ') }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<script setup lang="ts">
import UiButton from '../components/ui/UiButton.vue';
import UiCheckbox from '../components/ui/UiCheckbox.vue';
import UiInput from '../components/ui/UiInput.vue';
import UiIcon from '../components/ui/UiIcon.vue';
import { computed, onMounted, ref, watch } from 'vue';
import { activeWatch } from '../lib/activeWatch';
import TeamGroupFilters from '../components/analysis/TeamGroupFilters.vue';
import TacticSelect from '../components/analysis/TacticSelect.vue';
import Pitch from '../components/analysis/Pitch.vue';
import RemainingPlayers from '../components/analysis/RemainingPlayers.vue';
import PlayerPreview from '../components/PlayerPreview.vue';
import { myClubPlayers } from '../lib/my-player';
import { isOnLoan } from '../lib/models';
import { notify } from '../components/analysis/ToastHost.vue';
import { rowsById, state } from '../stores/state';
import {
  XI_FORMATIONS, XI_FORMATION_ALIASES,
  autoDetectBestFormation, averageScore, findOptimalLineup, fmtMeta, playingTimeXI,
  indexPositionScores, isValidFormation, selectedTeamGroups, slotFmPositions,
  type LineupResult, type Player, type RemainingGroup, type ScoreIndex, type Slot,
} from '../lib/bestxi';
import { metricValueColorClass } from '../lib/rankings';

type TacticPosition = Slot & { key: string; label: string };
type TacticCell = TacticPosition | null;

const tacticPosition = (
  key: string,
  label: string,
  role: string,
  line: string,
  side: string,
  t: number,
  l: number,
): TacticPosition => ({ key, label, role, line, side, t, l });

const TACTIC_ROWS: TacticCell[][] = [
  [null,
    tacticPosition('st-l', 'ST-L', 'af', 'fw', 'CL', 13, 30),
    tacticPosition('st', 'ST', 'af', 'fw', 'C', 13, 50),
    tacticPosition('st-r', 'ST-R', 'af', 'fw', 'CR', 13, 70),
    null,
  ],
  [
    tacticPosition('aml', 'AML', 'wing', 'am', 'L', 31, 10),
    tacticPosition('amc-l', 'AMC-L', 'am', 'am', 'CL', 31, 35),
    tacticPosition('amc', 'AMC', 'am', 'am', 'C', 31, 50),
    tacticPosition('amc-r', 'AMC-R', 'am', 'am', 'CR', 31, 65),
    tacticPosition('amr', 'AMR', 'wing', 'am', 'R', 31, 90),
  ],
  [
    tacticPosition('ml', 'ML', 'wing', 'cm', 'L', 49, 10),
    tacticPosition('mc-l', 'MC-L', 'cm', 'cm', 'CL', 49, 35),
    tacticPosition('mc', 'MC', 'cm', 'cm', 'C', 49, 50),
    tacticPosition('mc-r', 'MC-R', 'cm', 'cm', 'CR', 49, 65),
    tacticPosition('mr', 'MR', 'wing', 'cm', 'R', 49, 90),
  ],
  [
    tacticPosition('wbl', 'WBL', 'wb', 'dm', 'L', 66, 10),
    tacticPosition('dm-l', 'DM-L', 'dm', 'dm', 'CL', 66, 35),
    tacticPosition('dm', 'DM', 'dm', 'dm', 'C', 66, 50),
    tacticPosition('dm-r', 'DM-R', 'dm', 'dm', 'CR', 66, 65),
    tacticPosition('wbr', 'WBR', 'wb', 'dm', 'R', 66, 90),
  ],
  [
    tacticPosition('dl', 'DL', 'fb', 'df', 'L', 82, 10),
    tacticPosition('dc-l', 'DC-L', 'cd', 'df', 'CL', 82, 35),
    tacticPosition('dc', 'DC', 'cd', 'df', 'C', 82, 50),
    tacticPosition('dc-r', 'DC-R', 'cd', 'df', 'CR', 82, 65),
    tacticPosition('dr', 'DR', 'fb', 'df', 'R', 82, 90),
  ],
  [null, null, tacticPosition('gk', 'GK', 'gk', 'gk', 'C', 95, 50), null, null],
];

const TACTIC_POSITIONS = TACTIC_ROWS.flatMap((row) => row)
  .filter((position): position is TacticPosition => position !== null);

const TACTIC_SHAPE_GROUPS = [
  ['dl', 'dc-l', 'dc', 'dc-r', 'dr'],
  ['ml', 'mc-l', 'mc', 'mc-r', 'mr', 'wbl', 'dm-l', 'dm', 'dm-r', 'wbr'],
  ['aml', 'amc-l', 'amc', 'amc-r', 'amr'],
  ['st-l', 'st', 'st-r'],
] as const;

const editorOpen = ref(false);
const renameOpen = ref(false);
const renameValue = ref('');
const renameError = ref('');
const tacticError = ref('');
const gameTacticPending = ref(false);
const selectedTacticKeys = ref<string[]>([]);

const formationKey = computed({
  get: () => (XI_FORMATIONS[state.bestXiFormation] || state.xiCustomFormations[state.bestXiFormation] ? state.bestXiFormation : '4-3-3 DM Wide'),
  set: (value: string) => { state.bestXiFormation = value; },
});
const xiGenderOverride = ref<'men' | 'women' | null>(null);
const xiGender = computed<'men' | 'women'>({
  get: () => state.genderPreference === 'men'
    ? 'men'
    : state.genderPreference === 'women'
      ? 'women'
      : xiGenderOverride.value || (Number(state.meta?.myClubGender) === 1 ? 'women' : 'men'),
  set: (value) => { xiGenderOverride.value = value; },
});
const xiGenderCode = computed(() => xiGender.value === 'women' ? 1 : 0);
const formation = computed<Slot[]>(() => {
  const custom = state.xiCustomFormations[formationKey.value];
  return isValidFormation(custom)
    ? custom
    : XI_FORMATIONS[formationKey.value] || XI_FORMATIONS['4-3-3 DM Wide'];
});
const isCustomFormation = computed(() => isValidFormation(state.xiCustomFormations[formationKey.value]));
const selectedTacticSlots = computed<Slot[]>(() =>
  TACTIC_POSITIONS
    .filter((position) => selectedTacticKeys.value.includes(position.key))
    .map(({ key: _key, label: _label, ...slot }) => ({ ...slot })),
);
const tacticShape = computed(() => TACTIC_SHAPE_GROUPS
  .map((group) => group.filter((key) => selectedTacticKeys.value.includes(key)).length)
  .filter((count) => count > 0)
  .join('-') || 'Custom');
const tacticName = computed(() => nextTacticName(tacticShape.value));
const threshold = computed(() => Math.max(1, Math.min(20, Number(state.xiProfThreshold) || 15)));
const groups = computed(() => selectedTeamGroups(state.xiTeamFilter));

const automatic = ref<Record<string, string>>({});
const checking = ref(false);
watch(() => state.players, () => { automatic.value = {}; });
async function autoUnavailable() {
  if (checking.value || !fullSquad.value.length) return;
  const snapshot = state.players;
  const ids = fullSquad.value.map(player => Number(player.id));
  checking.value = true;
  try {
    const { blocked, checked } = await window.api.checkAvailability(ids);
    if (snapshot !== state.players) return;
    const next = { ...automatic.value };
    for (const id of checked) delete next[id];
    automatic.value = { ...next, ...blocked };
    const missing = ids.length - checked.length;
    const message = `FM flagged ${Object.keys(blocked).length} of ${ids.length} players.`;
    notify(missing ? `${message} Injury or suspension data incomplete for ${missing}.` : message, missing ? 'warning' : 'success');
  } catch (error) {
    notify(error instanceof Error ? error.message : String(error), 'error');
  } finally {
    checking.value = false;
  }
}

function isIgnored(id: number | string): boolean {
  if (automatic.value[id]) return true;
  const ignored = state.xiIgnored as unknown;
  return ignored instanceof Set ? ignored.has(id) : Array.isArray(ignored) && ignored.includes(id);
}
function ignore(id: number | string): void {
  const ignored = state.xiIgnored as unknown;
  if (ignored instanceof Set) ignored.add(id);
  else state.xiIgnored = [...(Array.isArray(ignored) ? ignored : []), id] as never;
}
function clearIgnored(): void {
  automatic.value = {};
  const ignored = state.xiIgnored as unknown;
  if (ignored instanceof Set) ignored.clear();
  else state.xiIgnored = [] as never;
}
function restore(id: number | string): void {
  delete automatic.value[id];
  const ignored = state.xiIgnored as unknown;
  if (ignored instanceof Set) ignored.delete(id);
  else state.xiIgnored = (Array.isArray(ignored) ? ignored : []).filter((item) => item !== id) as never;
}

const myClub = computed(() => String(state.meta?.myClub || '').trim().toLowerCase());
const goBestXi = ref<Record<string, any> | null>(null);
const goBestXiError = ref(false);
const goBestXiPending = ref(false);
let bestXiRevision = 0;
const useGoBestXi = computed(() => {
  state.dataReady;
  return window.api?.host === 'wails';
});
const playersById = computed(() => useGoBestXi.value
  ? new Map(Object.entries(remotePlayers.value))
  : rowsById(state.players));
function playersForIds(ids: unknown): Player[] {
  if (!Array.isArray(ids)) return [];
  return ids
    .map((id: number | string) => playersById.value.get(String(id)))
    .filter((player: Player | undefined): player is Player =>
      !!player && Number(player.gender || 0) === xiGenderCode.value);
}
const fullSquad = computed<Player[]>(() => {
  if (useGoBestXi.value) {
    return playersForIds(goBestXi.value?.squadIds);
  }
  return myClubPlayers(state.players || [], state.meta, [...groups.value], xiGenderCode.value);
});
const squad = computed<Player[]>(() => useGoBestXi.value
  ? playersForIds(goBestXi.value?.activeSquadIds)
  : fullSquad.value.filter((player) => !isIgnored(player.id) && !isOnLoan(player)));
const ignoredPlayers = computed<Player[]>(() => (useGoBestXi.value
  ? playersForIds(goBestXi.value?.ignoredIds)
  : fullSquad.value.filter((player) => isIgnored(player.id) || isOnLoan(player)))
  .filter((player) => !state.xiHideLoan || !isOnLoan(player)));
const ignoredIds = computed(() => {
  const value = state.xiIgnored as unknown;
  const manual = value instanceof Set ? [...value] : Array.isArray(value) ? value : [];
  return [...manual, ...Object.keys(automatic.value).map(Number)];
});
const allPlayerIds = computed<number[] | null>(() => useGoBestXi.value ? null : (state.players || []).map((player) => player.id));
const remotePlayers = ref<Record<string, any>>({});
const remotePlayerRequests = new Set<string>();
async function ensureRemotePlayers(ids: Iterable<unknown>): Promise<void> {
  if (!useGoBestXi.value || !window.api?.playersById) return;
  const want: string[] = [];
  for (const raw of ids) {
    if (raw == null) continue;
    const id = String(raw);
    if (!id || remotePlayers.value[id] || remotePlayerRequests.has(id)) continue;
    remotePlayerRequests.add(id);
    want.push(id);
  }
  if (!want.length) return;
  try {
    const patch = await window.api.playersById(want);
    if (patch && typeof patch === 'object') remotePlayers.value = { ...remotePlayers.value, ...patch };
  } catch {
    /* Optional rows. */
  } finally {
    for (const id of want) remotePlayerRequests.delete(id);
  }
}
function collectBestXiIds(value: unknown, out: Set<unknown>, depth = 0, inArray = false): void {
  if (depth > 8 || value == null) return;
  if (Array.isArray(value)) {
    for (const item of value) {
      if (typeof item === 'number' || typeof item === 'string') {
        if (/^\d+$/.test(String(item))) out.add(item);
      } else if (item && typeof item === 'object') collectBestXiIds(item, out, depth + 1, true);
    }
    return;
  }
  if (typeof value === 'object') {
    for (const [key, item] of Object.entries(value as Record<string, unknown>)) {
      if (key === 'scores' || key === 'score' || key === 'average') continue;
      if ((key === 'playerId' || key === 'id') && (typeof item === 'number' || typeof item === 'string')) {
        if (/^\d+$/.test(String(item))) out.add(item);
      } else collectBestXiIds(item, out, depth + 1, false);
    }
  }
}

function scoreIndex(mode: 'meta' | 'metapa'): ScoreIndex {
  if (!useGoBestXi.value) return indexPositionScores(squad.value, mode);
  const source = goBestXi.value?.scores?.[mode] || {};
  const index: ScoreIndex = new Map();
  for (const [id, values] of Object.entries(source)) {
    const player = playersById.value.get(id);
    if (!player || !values || typeof values !== 'object') continue;
    const positions = new Map<string, number>();
    for (const [position, value] of Object.entries(values)) {
      if (typeof value === 'number' && Number.isFinite(value)) positions.set(position, value);
    }
    index.set(player, positions);
  }
  return index;
}

const metaIndex = computed<ScoreIndex>(() => scoreIndex('meta'));
const paIndex = computed<ScoreIndex>(() => scoreIndex('metapa'));

function localLineup(mode: 'meta' | 'metapa'): LineupResult {
  return findOptimalLineup(
    squad.value,
    formation.value,
    mode === 'meta' ? metaIndex.value : paIndex.value,
    threshold.value,
  );
}

function decodeLineup(raw: any): LineupResult {
  const lineup = (Array.isArray(raw?.lineup) ? raw.lineup : []).map((slot: any) => {
    const player = slot?.playerId == null ? null : playersById.value.get(String(slot.playerId)) || null;
    return {
      player,
      score: Number(slot?.score) || 0,
      group: typeof slot?.group === 'string' ? slot.group : null,
      pos: String(slot?.pos || ''),
      role: String(slot?.role || ''),
      t: Number(slot?.t) || 0,
      l: Number(slot?.l) || 0,
    };
  });
  const average = raw?.average == null ? null : Number(raw.average);
  return {
    lineup,
    score: Number(raw?.score) || 0,
    average: Number.isFinite(average) ? average : null,
    filled: Number(raw?.filled) || 0,
  };
}

const metaResult = computed(() =>
  useGoBestXi.value
    ? decodeLineup(goBestXi.value?.meta)
    : localLineup('meta'),
);
const paResult = computed(() =>
  useGoBestXi.value
    ? decodeLineup(goBestXi.value?.metapa)
    : localLineup('metapa'),
);

function playersRemaining(result: { lineup: { player: Player | null }[] }): Player[] {
  const starters = new Set(result.lineup.map((slot) => slot.player?.id).filter(Boolean));
  return squad.value.filter((p) => !starters.has(p.id));
}

function goRemaining(mode: 'meta' | 'metapa'): Player[] {
  const groups = goBestXi.value?.remaining?.[mode];
  if (!Array.isArray(groups)) return [];
  const seen = new Set<string>();
  const remaining: Player[] = [];
  for (const group of groups as RemainingGroup[]) {
    for (const row of group.rows || []) {
      const id = String((row as any).playerId);
      const player = playersById.value.get(id);
      if (player && !seen.has(id)) {
        seen.add(id);
        remaining.push(player);
      }
    }
  }
  return remaining;
}

const metaRemainingPlayers = computed(() =>
  useGoBestXi.value && goBestXi.value
    ? goRemaining('meta')
    : playersRemaining(metaResult.value),
);
const paRemainingPlayers = computed(() =>
  useGoBestXi.value && goBestXi.value
    ? goRemaining('metapa')
    : playersRemaining(paResult.value),
);

activeWatch(watch(
  () => ({
    ids: allPlayerIds.value,
    ready: state.dataReady,
    club: myClub.value,
    gender: xiGenderCode.value,
    groups: [...groups.value],
    ignoredIds: ignoredIds.value,
    formation: formation.value,
    threshold: threshold.value,
    go: useGoBestXi.value,
  }),
  async (request) => {
    const revision = ++bestXiRevision;
    goBestXi.value = null;
    goBestXiError.value = false;
    if (!request.go || !request.ready || !window.api?.calculateBestXI) return;
    goBestXiPending.value = true;
    try {
      const result = await window.api.calculateBestXI({
        ids: request.ids,
        club: request.club,
        gender: request.gender,
        groups: request.groups,
        ignoredIds: request.ignoredIds,
        formation: request.formation,
        threshold: request.threshold,
      });
      if (revision === bestXiRevision) {
        goBestXi.value = result;
        const wanted = new Set<unknown>();
        collectBestXiIds(result, wanted);
        void ensureRemotePlayers(wanted);
      }
    } catch {
      if (revision === bestXiRevision) goBestXiError.value = true;
    } finally {
      if (revision === bestXiRevision) goBestXiPending.value = false;
    }
  },
  { deep: true, immediate: true },
));

async function autoFormation(): Promise<void> {
  if (!myClub.value) {
    notify('Set your club in Settings first.', 'warning');
    return;
  }
  if (useGoBestXi.value) {
    if (!window.api?.calculateBestXI) {
      notify('Go could not calculate a formation.', 'error');
      return;
    }
    const revision = ++bestXiRevision;
    goBestXi.value = null;
    goBestXiPending.value = true;
    try {
      const result = await window.api.calculateBestXI({
        ids: allPlayerIds.value,
        club: myClub.value,
        gender: xiGenderCode.value,
        groups: [...groups.value],
        ignoredIds: ignoredIds.value,
        threshold: threshold.value,
        auto: true,
      });
      if (revision !== bestXiRevision) return;
      const wanted = new Set<unknown>();
      collectBestXiIds(result, wanted);
      void ensureRemotePlayers(wanted);
      if (typeof result.key === 'string' && result.key) {
        state.bestXiFormation = result.key;
        const average = Number(result.result?.average);
        notify(`Auto formation: ${result.key} · ${fmtMeta(Number.isFinite(average) ? average : null)}`, 'success');
      } else {
        notify('No useful formation found for this squad.', 'warning');
      }
    } catch {
      if (revision === bestXiRevision) notify('Go could not calculate a formation.', 'error');
    } finally {
      if (revision === bestXiRevision) goBestXiPending.value = false;
    }
    return;
  }
  const best = autoDetectBestFormation(squad.value, 'meta', threshold.value);
  if (best.key) {
    state.bestXiFormation = best.key;
    const average = averageScore(best.result);
    notify(`Auto formation: ${best.key} · ${fmtMeta(average)}`, 'success');
  } else {
    notify('No useful formation found for this squad.', 'warning');
  }
}

function openPlayer(player: Player): void {
  state.selected = player;
}

const remainingPositions = computed(() => [...new Set(formation.value.flatMap(slotFmPositions))]);

// FMPositionHelper.PositionID, including left/right central slots.
const pitchKeys = ['', 'gk', 'dr', 'dc-r', 'dc', 'dc-l', 'dl', 'wbr', 'dm-r', 'dm', 'dm-l', 'wbl',
  'mr', 'mc-r', 'mc', 'mc-l', 'ml', 'amr', 'amc-r', 'amc', 'amc-l', 'aml', 'st-r', 'st', 'st-l'];
const picking = ref('');
const happinessResult = computed(() => playingTimeXI(squad.value, formation.value, metaIndex.value, threshold.value));
const pickLabels = { meta: 'Meta', metapa: 'PA Meta', happiness: 'Playing time' };
async function pickXI(mode: keyof typeof pickLabels) {
  if (picking.value || !window.api?.pickBestXI) return;
  const result = mode === 'meta' ? metaResult.value : mode === 'metapa' ? paResult.value : happinessResult.value;
  const players = result.lineup.map(({ player }, i) => ({
    id: Number(player?.id), position: pitchKeys.indexOf(tacticKeyForSlot(formation.value[i]) ?? ''),
  }));
  picking.value = mode;
  try {
    await window.api.pickBestXI(players);
    notify(`${pickLabels[mode]} starting XI verified in FM.`, 'success');
  } catch (error) {
    notify(error instanceof Error ? error.message : String(error), 'error');
  } finally {
    picking.value = '';
  }
}

function tacticKeyForSlot(slot: Slot): string | null {
  const position = slotFmPositions(slot)[0];
  const suffix = slot.side === 'CL' || slot.side === 'L' ? '-l' : slot.side === 'CR' || slot.side === 'R' ? '-r' : '';
  switch (position) {
    case 'ST': return `st${suffix}`;
    case 'AMC': return `amc${suffix}`;
    case 'MC': return `mc${suffix}`;
    case 'DM': return `dm${suffix}`;
    case 'DC': return `dc${suffix}`;
    case 'AML': return 'aml';
    case 'AMR': return 'amr';
    case 'ML': return 'ml';
    case 'MR': return 'mr';
    case 'WBL': return 'wbl';
    case 'WBR': return 'wbr';
    case 'DL': return 'dl';
    case 'DR': return 'dr';
    case 'GK': return 'gk';
    default: return null;
  }
}

function keysForFormation(slots: Slot[]): string[] {
  return [...new Set(slots.map(tacticKeyForSlot).filter((key): key is string => !!key))]
    .filter((key) => TACTIC_POSITIONS.some((position) => position.key === key));
}

function nextTacticName(shape: string): string {
  return uniqueTacticName(`Custom ${shape}`);
}

function uniqueTacticName(base: string): string {
  const isUsed = (name: string) => !!XI_FORMATIONS[name] || !!state.xiCustomFormations[name];
  if (!isUsed(base)) return base;
  let index = 2;
  while (isUsed(`${base} (${index})`)) index += 1;
  return `${base} (${index})`;
}

function shapeName(slots: Slot[]): string {
  const keys = keysForFormation(slots);
  return TACTIC_SHAPE_GROUPS
    .map((group) => group.filter((key) => keys.includes(key)).length)
    .filter((count) => count > 0)
    .join('-') || 'Custom';
}

async function importGameTactic(): Promise<void> {
  if (!window.api?.importGameTactic) {
    notify('Import from game is available in the Wails app.', 'warning');
    return;
  }
  if (gameTacticPending.value) return;

  gameTacticPending.value = true;
  try {
    const ids = await window.api.importGameTactic();
    const keys = ids.map(id => pitchKeys[id]);
    const slots = TACTIC_POSITIONS.filter(p => keys.includes(p.key))
      .map(({ key, label, ...slot }) => slot);
    if (!keys.includes('gk') || !isValidFormation(slots)) {
      notify('The game did not return a valid in-possession shape.', 'error');
      return;
    }

    const name = uniqueTacticName(`Game ${shapeName(slots)} · IP`);
    state.xiCustomFormations = {
      ...state.xiCustomFormations,
      [name]: slots,
    };
    state.bestXiFormation = name;
    editorOpen.value = false;
    notify(`In-possession tactic imported: ${name}`, 'success');
  } catch (error) {
    notify(error instanceof Error ? error.message : String(error), 'error');
  } finally {
    gameTacticPending.value = false;
  }
}

function openTacticBuilder(): void {
  tacticError.value = '';
  selectedTacticKeys.value = keysForFormation(formation.value);
  editorOpen.value = true;
}

function toggleTacticPosition(key: string): void {
  tacticError.value = '';
  const current = selectedTacticKeys.value;
  if (current.includes(key)) {
    selectedTacticKeys.value = current.filter((item) => item !== key);
    return;
  }
  if (current.length >= 11) {
    tacticError.value = 'A tactic can contain exactly 11 positions.';
    return;
  }
  selectedTacticKeys.value = [...current, key];
}

function renameCustomFormation(): void {
  const current = formationKey.value;
  if (!isCustomFormation.value) return;
  renameValue.value = current;
  renameError.value = '';
  renameOpen.value = true;
}

function saveRename(): void {
  const current = formationKey.value;
  const name = renameValue.value.trim();
  renameError.value = '';
  if (!name) {
    renameError.value = 'Enter a tactic name.';
    return;
  }
  if (name === current) {
    renameOpen.value = false;
    return;
  }
  if (XI_FORMATIONS[name] || state.xiCustomFormations[name]) {
    renameError.value = 'That tactic name is already in use.';
    return;
  }
  const next = { ...state.xiCustomFormations, [name]: state.xiCustomFormations[current] };
  delete next[current];
  state.xiCustomFormations = next;
  state.bestXiFormation = name;
  renameOpen.value = false;
  notify(`Tactic renamed to ${name}`, 'success');
}

function deleteCustomFormation(): void {
  const name = formationKey.value;
  if (!isCustomFormation.value) return;
  if (!window.confirm(`Delete custom tactic "${name}"?`)) return;
  const next = { ...state.xiCustomFormations };
  delete next[name];
  state.xiCustomFormations = next;
  state.bestXiFormation = '4-3-3 DM Wide';
  renameOpen.value = false;
  notify(`Custom tactic deleted: ${name}`, 'success');
}

function saveTactic(): void {
  tacticError.value = '';
  if (selectedTacticKeys.value.length !== 11 || !isValidFormation(selectedTacticSlots.value)) {
    tacticError.value = 'Select exactly 11 positions before saving.';
    return;
  }
  const name = tacticName.value;
  state.xiCustomFormations = {
    ...state.xiCustomFormations,
    [name]: selectedTacticSlots.value.map((slot) => ({ ...slot })),
  };
  state.bestXiFormation = name;
  editorOpen.value = false;
  notify(`Custom tactic added: ${name}`, 'success');
}

onMounted(() => {
  const alias = XI_FORMATION_ALIASES[state.bestXiFormation];
  if (alias) state.bestXiFormation = alias;
});
</script>

<template>
  <div class="flex h-full min-h-0 min-w-0 gap-3">
  <div class="min-h-0 min-w-0 flex-1 space-y-4 overflow-y-auto pr-2">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2">
        <h1 class="text-lg font-semibold text-slate-100">Tactic</h1>
        <UiButton v-if="useGoBestXi" type="button" class="border border-rose-400/50 px-3 py-1.5 text-xs text-rose-200"
                  :disabled="checking || !fullSquad.length || !!picking" @click="autoUnavailable">
          {{ checking ? 'Checking FM…' : 'Set Auto Unavailable' }}
        </UiButton>
      </div>
      <div class="flex flex-wrap items-center gap-2">
        <UiButton type="button" class="rounded-md bg-emerald-400 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:brightness-110"
                 @click="autoFormation"><UiIcon name="wand" /> Auto formation</UiButton>
        <label class="inline-flex items-center gap-2 rounded border border-slate-600 bg-slate-900 px-2 py-1 text-xs text-slate-300">
          Min. position proficiency
          <UiInput v-model.number="state.xiProfThreshold" type="number" min="1" max="20" step="1"
                 class="w-14 rounded border border-slate-600 bg-slate-800 px-2 py-1 text-right text-slate-100" />
        </label>
        <TacticSelect v-model="formationKey" aria-label="Best XI tactic" />
        <UiButton type="button" :disabled="gameTacticPending"
                  class="rounded-md border border-emerald-400/60 px-2.5 py-1.5 text-xs font-semibold text-emerald-200 hover:bg-emerald-400/10 disabled:opacity-50"
                  title="Open FM's Tactics screen and select In Possession first"
                  @click="importGameTactic">
          <UiIcon name="download" /> {{ gameTacticPending ? 'Reading FM…' : 'Import from FM' }}
        </UiButton>
        <UiButton type="button" class="rounded-md bg-emerald-400 px-3 py-1.5 text-xs font-semibold text-slate-950 hover:brightness-110"
                 @click="openTacticBuilder"><UiIcon name="plus" /> Add tactic</UiButton>
        <template v-if="isCustomFormation">
           <UiButton type="button" class="rounded-md border border-slate-600 px-2.5 py-1.5 text-xs text-slate-200 hover:border-emerald-400"
                  @click="renameCustomFormation">Rename</UiButton>
          <UiButton type="button" class="rounded-md border border-red-400/50 px-2.5 py-1.5 text-xs text-red-300 hover:bg-red-400/10"
                  @click="deleteCustomFormation">Delete</UiButton>
        </template>
      </div>
    </header>

     <section v-if="renameOpen" class="flex flex-wrap items-end gap-2 rounded-lg border border-slate-700 bg-slate-900 p-3">
       <label class="min-w-0 flex-1 text-xs text-slate-400">
        Tactic name
         <UiInput v-model="renameValue" autofocus class="mt-1 w-full rounded border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-slate-100"
               @keyup.enter="saveRename" />
      </label>
       <UiButton type="button" class="rounded bg-emerald-400 px-3 py-1.5 text-xs font-semibold text-slate-950" @click="saveRename">Save</UiButton>
       <UiButton type="button" class="rounded border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-white/5"
              @click="renameOpen = false">Cancel</UiButton>
      <p v-if="renameError" class="basis-full text-xs text-rose-300">{{ renameError }}</p>
    </section>

     <section v-if="editorOpen" class="space-y-3 rounded-lg border border-slate-700 bg-slate-900 p-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 class="text-sm font-semibold text-slate-100">Add custom tactic</h2>
           <p class="text-xs text-slate-400">Choose 11 position boxes. The tactic name is generated automatically.</p>
        </div>
         <div class="rounded-full border border-slate-700 bg-slate-950 px-2.5 py-1 text-xs text-slate-400">
          {{ selectedTacticKeys.length }} / 11
        </div>
      </div>
       <div class="flex flex-wrap items-center justify-between gap-2 rounded border border-slate-700 bg-slate-950 px-3 py-2">
        <span class="text-xs font-semibold text-slate-100">{{ tacticName }}</span>
         <span class="text-xs text-slate-400">Click a box to select or remove it</span>
      </div>
       <div class="mx-auto max-w-3xl space-y-4 rounded-lg border border-emerald-100/20 bg-emerald-950 p-5">
        <div v-for="(row, rowIndex) in TACTIC_ROWS" :key="rowIndex" class="grid grid-cols-5 gap-3">
          <template v-for="(cell, cellIndex) in row" :key="cell?.key || `${rowIndex}-${cellIndex}`">
              <UiButton v-if="cell" type="button"
                      class="min-h-10 rounded-lg border-2 p-1 text-xs font-bold leading-tight transition hover:-translate-y-px"
                      :class="selectedTacticKeys.includes(cell.key)
                        ? '!border-solid !border-emerald-300 !bg-emerald-400 !text-slate-950 shadow-md hover:!border-emerald-200'
                        : '!border-dashed !border-slate-500 !bg-slate-950/35 !text-slate-300 hover:!border-slate-400'"
                     :aria-pressed="selectedTacticKeys.includes(cell.key)"
                     @click="toggleTacticPosition(cell.key)">{{ selectedTacticKeys.includes(cell.key) ? '✓ ' : '' }}{{ cell.label }}</UiButton>
             <span v-else class="min-h-10"></span>
          </template>
        </div>
      </div>
      <p v-if="tacticError" class="text-xs text-rose-300">{{ tacticError }}</p>
       <div class="flex flex-wrap gap-2">
         <UiButton type="button" class="rounded bg-emerald-400 px-3 py-1.5 text-xs font-semibold text-slate-950"
                :disabled="selectedTacticKeys.length !== 11" @click="saveTactic">Add tactic</UiButton>
         <UiButton type="button" class="rounded border border-slate-700 px-3 py-1.5 text-xs text-slate-200 hover:bg-white/5"
                @click="editorOpen = false">Cancel</UiButton>
      </div>
    </section>

      <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-slate-700 bg-slate-900 px-4 py-2.5">
        <TeamGroupFilters v-model="state.xiTeamFilter" label="Teams" />
        <label class="inline-flex cursor-pointer items-center gap-2 text-xs text-slate-300">
          <UiCheckbox v-model="state.xiHideLoan" aria-label="Hide on loan" />
          Hide on loan
        </label>
        <fieldset v-if="state.genderPreference === 'both'" class="flex items-center gap-3 text-xs text-slate-300" aria-label="Best XI gender">
          <legend class="sr-only">Best XI gender</legend>
          <span class="text-slate-400">Gender</span>
          <label class="inline-flex items-center gap-1.5">
            <input v-model="xiGender" type="radio" value="men" class="accent-emerald-400" />
            Men
          </label>
          <label class="inline-flex items-center gap-1.5">
            <input v-model="xiGender" type="radio" value="women" class="accent-emerald-400" />
            Women
          </label>
        </fieldset>
        <span v-else class="text-xs text-slate-400">Squad: {{ xiGender === 'women' ? 'Women' : 'Men' }}</span>
      </div>

     <section v-if="myClub && ignoredPlayers.length" class="flex flex-wrap items-center gap-2 rounded-lg border border-red-800 bg-red-950/40 p-3">
       <h2 class="text-xs font-semibold text-red-300">Unavailable ({{ ignoredPlayers.length }})</h2>
       <div v-for="player in ignoredPlayers" :key="player.id" class="inline-flex items-center gap-1 rounded border border-red-900 bg-slate-950 px-2 py-1">
         <button type="button" class="text-xs text-rose-100 hover:text-white" @click="openPlayer(player)">
           {{ player.name }} <span v-if="isOnLoan(player)" class="text-rose-300">· On loan</span>
            <span v-else-if="automatic[player.id]" class="text-rose-300">· {{ automatic[player.id] }}</span>
         </button>
         <UiButton v-if="!isOnLoan(player)" type="button" class="text-xs text-emerald-300" :title="`Restore ${player.name}`"
                   :aria-label="`Restore ${player.name}`" @click="restore(player.id)"><UiIcon name="plus" /></UiButton>
       </div>
       <UiButton type="button" class="ml-auto border border-red-400/50 px-2 text-xs text-red-300" @click="clearIgnored">Clear all</UiButton>
     </section>

     <div v-if="!myClub" class="rounded-lg border border-dashed border-slate-700 px-4 py-10 text-center text-sm text-slate-400">
      Set your club in Settings to build a Best XI.
    </div>

       <div v-else class="w-full min-w-0 overflow-x-auto pb-2">
        <div class="grid min-w-[1160px] grid-cols-[repeat(2,minmax(0,1.55fr)_minmax(220px,1fr))] gap-3">
       <section class="flex min-h-[650px] min-w-0 flex-col gap-2 overflow-hidden rounded-lg border border-slate-700 bg-slate-900 p-2">
         <div class="flex items-center justify-between border-b border-slate-700 px-2 py-1">
            <h2 class="text-sm font-bold text-amber-300">Best XI Meta</h2>
           <UiButton v-if="useGoBestXi" class="bg-emerald-400 px-2 py-1 text-xs text-slate-950" :disabled="checking || !!picking || metaResult.filled !== 11"
             title="Open the matching tactic in FM first" @click="pickXI('meta')">{{ picking === 'meta' ? 'Picking…' : 'Set Pick' }}</UiButton>
         </div>
          <Pitch class="min-h-0 flex-1" :lineup="metaResult.lineup" title="Best XI" score-key="meta" @ignore="ignore" @select="openPlayer" />
          <div class="flex min-h-8 items-center justify-between gap-2 rounded-md border border-slate-600 bg-slate-950 px-2 py-1 text-xs text-slate-400">
           <span>Average XI meta score:</span>
            <strong :class="metricValueColorClass('meta', metaResult.average)">{{ fmtMeta(metaResult.average) }}</strong>
         </div>
       </section>

       <RemainingPlayers class="flex h-[650px] min-w-0 flex-col overflow-hidden rounded-lg border border-slate-700 bg-slate-900"
                         :players="metaRemainingPlayers" :scores="metaIndex" :threshold="threshold" :positions="remainingPositions"
                         label="Remaining players · Meta" score-label="Meta" score-key="meta"
                        @ignore="ignore" @select="openPlayer" />

       <section class="flex min-h-[650px] min-w-0 flex-col gap-2 overflow-hidden rounded-lg border border-slate-700 bg-slate-900 p-2">
         <div class="flex items-center justify-between border-b border-slate-700 px-2 py-1">
            <h2 class="text-sm font-bold text-amber-300">Best XI PA Meta</h2>
           <UiButton v-if="useGoBestXi" class="bg-emerald-400 px-2 py-1 text-xs text-slate-950" :disabled="checking || !!picking || paResult.filled !== 11"
             title="Open the matching tactic in FM first" @click="pickXI('metapa')">{{ picking === 'metapa' ? 'Picking…' : 'Set Pick' }}</UiButton>
         </div>
          <Pitch class="min-h-0 flex-1" :lineup="paResult.lineup" title="Best XI" score-key="metapa" @ignore="ignore" @select="openPlayer" />
         <div class="flex min-h-8 items-center justify-between gap-2 rounded-md border border-slate-600 bg-slate-950 px-2 py-1 text-xs text-slate-400">
           <span>Average XI PA Meta score:</span>
           <strong :class="metricValueColorClass('metapa', paResult.average)">{{ fmtMeta(paResult.average) }}</strong>
        </div>
      </section>

        <RemainingPlayers class="flex h-[650px] min-w-0 flex-col overflow-hidden rounded-lg border border-slate-700 bg-slate-900"
                          :players="paRemainingPlayers" :scores="paIndex" :threshold="threshold" :positions="remainingPositions"
                          label="Remaining players · PA Meta" score-label="PA Meta" score-key="metapa"
                          @ignore="ignore" @select="openPlayer" />
        <section class="col-start-1 flex min-w-0 flex-col gap-2 rounded-lg border border-slate-700 bg-slate-900 p-2">
          <div class="flex items-center justify-between border-b border-slate-700 px-2 py-1">
            <h2 class="text-sm font-bold text-amber-300">Lowest playing time happiness</h2>
            <UiButton v-if="useGoBestXi" class="bg-emerald-400 px-2 py-1 text-xs text-slate-950"
                      :disabled="!!picking || checking || happinessResult.filled !== 11" @click="pickXI('happiness')">
              {{ picking === 'happiness' ? 'Picking…' : 'Set Pick' }}
            </UiButton>
          </div>
          <Pitch v-if="happinessResult.filled" class="min-h-[540px]" :lineup="happinessResult.lineup"
                 title="Playing time happiness" score-key="happiness" @ignore="ignore" @select="openPlayer" />
          <p v-else class="p-3 text-xs text-slate-400">No eligible players with playing time scores. Scan your squad in FM.</p>
          <p class="px-2 pb-1 text-xs text-slate-400">{{ happinessResult.filled }}/11 · Lower scores mean less satisfied. Meta breaks ties.</p>
        </section>
        </div>
      </div>

       <div v-if="goBestXiError" class="rounded border border-rose-800 bg-rose-950/40 px-3 py-2 text-xs text-rose-300">
         Go could not calculate Best XI. Change the selection or reload the snapshot to retry.
       </div>
       <div v-else-if="goBestXiPending" class="rounded border border-slate-700 bg-slate-900 px-3 py-2 text-xs text-slate-400">
         Calculating Best XI…
       </div>

  </div>
  <PlayerPreview v-if="state.mode === 'bestxi' && state.selected" :player="state.selected" @close="state.selected = null" />
  </div>
</template>

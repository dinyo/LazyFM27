import { computed, reactive, ref } from 'vue';
import { refreshPresetViews } from '../stores/state';
import { cancelSnapshotCacheWrite } from './snapshotCache';
import matchLab from '../presets/match_lab';
import * as models from './models';

export type WeightSegment = { from: number; to: number; pts: number };
export type Synergy = {
  blendProduct?: boolean;
  attributes: string[];
  from?: number;
  to?: number;
  points?: number;
};
export type PresetData = {
  name: string;
  baseline: number;
  ignore_zero_attributes?: boolean;
  proficiency_baseline?: number;
  group_scale?: Record<string, number>;
  proficiency_test?: {
    points?: number;
    from?: number;
    to?: number;
    range?: number;
    segments?: WeightSegment[];
    by_group?: Record<string, WeightSegment[]>;
  };
  attr_test_ranges?: Record<string, number>;
  position_weights: Record<string, Record<string, number | WeightSegment[]>>;
  synergies?: Record<string, Synergy[]>;
  [key: string]: unknown;
};
export type BuiltIn = { key: string; label: string; note: string; data: PresetData };

const asPreset = (json: unknown): PresetData => JSON.parse(JSON.stringify(json)) as PresetData;

/** The first preset is the default when no saved selection exists. */
export const builtIns: BuiltIn[] = [
  {
    key: 'default_match_lab',
    label: 'FM27 Match Lab',
    note: 'One impact scale for all outfield positions. Goalkeepers use a separate scale. MC and WM weights are estimated.',
    data: asPreset(matchLab),
  },
];

const STORAGE_KEY = 'fm27ms_meta_preset';
const PROJECTION_KEY = 'fm27ms_projection_mode';
type ProjectionMode = 'new' | 'legacy';
function savedProjection(): ProjectionMode {
  try {
    return localStorage.getItem(PROJECTION_KEY) === 'legacy' ? 'legacy' : 'new';
  } catch {
    return 'new';
  }
}
const projection = ref<ProjectionMode>(savedProjection());
export const projectionMode = computed(() => projection.value);

export function changeProjection(mode: ProjectionMode) {
  if (mode !== projection.value) return applyPreset(current.data, current.source, mode);
}
// Fingerprints of shipped JSON versions. Edited copies can share their name.
function retiredBuiltIn(raw: string): boolean {
  const expected = new Map([
    [5979, 836320195], [9936, 411251214], [9962, -1224747942], [9950, 539382845],
    [3758, -1189493656], [3755, 1626401687], [6241, -679023235], [9945, -1387827066],
    [3746, 684180126], [3743, 363185143], [6229, -1955153827], [3637, 970318433],
  ]).get(raw.length);
  if (expected === undefined) return false;
  let hash = 0;
  for (const c of raw) hash = (31 * hash + c.charCodeAt(0)) | 0;
  return hash === expected;
}
function readStored(): PresetData | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PresetData>;
    if (parsed?.name === 'FM27 Meta v2' || retiredBuiltIn(raw)) {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(matchLab));
      return matchLab;
    }
    return parsed && parsed.baseline != null && parsed.position_weights ? (parsed as PresetData) : null;
  } catch {
    return null;
  }
}

const initial = readStored() ?? builtIns[0].data;
const current = reactive<{ data: PresetData; source: string }>({
  data: asPreset(initial),
  source: JSON.stringify(initial) === JSON.stringify(matchLab) ? builtIns[0].key : 'custom',
});
export const activePreset = computed(() => current.data);
export const activeKey = computed(() => current.source);

export const presetBusy = ref(false);
export const presetError = ref('');

/** Install a preset, persist it and refresh every cached score. */
export async function applyPreset(data: PresetData, source = 'custom', mode = projection.value): Promise<void> {
  if (presetBusy.value) return;
  presetBusy.value = true;
  presetError.value = '';
  cancelSnapshotCacheWrite();
  try {
    const next = asPreset(data);
    const runtime = { ...next, projection_mode: mode };
    const results = await window.api?.setDomainPreset?.(runtime);
    // Publish the revision only once the rows contain the new scores.
    if (results) models.applyDomainResults(results);
    models.applyMetaPreset(runtime);
    window.__lazyfmDomainPreset = runtime;
    projection.value = mode;
    current.data = next;
    current.source = source;
    refreshPresetViews();
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
      localStorage.setItem(PROJECTION_KEY, mode);
    } catch {
      presetError.value = 'Preset applied, but could not be saved.';
    }
  } catch (err) {
    presetError.value = `Could not apply preset: ${err instanceof Error ? err.message : String(err)}`;
  } finally {
    presetBusy.value = false;
  }
}
export function loadBuiltIn(key: string): void {
  const preset = builtIns.find((b) => b.key === key);
  if (preset) applyPreset(preset.data, preset.key);
}
/** Call once at startup so models and the UI agree on the active preset. */
export function initPresets(): void {
  // loadSnapshot sends this preset to Go on startup.
  const runtime = { ...asPreset(current.data), projection_mode: projection.value };
  window.__lazyfmDomainPreset = runtime;
  models.applyMetaPreset(runtime);
}

/** Pairwise synergy bonus from the active preset (clamped, saturating between from and to). */
export function synergyBonus(p: { attrs?: Record<string, number>; _metaGroup?: string | null }): number {
  const domain = (p as any)?._domain;
  const group = models.metaGroup(p);
  if (!group) return 0;
  const domainBonus = domain?.synergyByGroup?.[group];
  if (Number.isFinite(domainBonus)) return domainBonus;
  if (domain) return 0;
  const list = current.data.synergies?.[group];
  if (!Array.isArray(list) || !p?.attrs) return 0;
  return list.reduce((sum, s) => sum + models.metaSynergyContribution(s, key => p.attrs?.[key] ?? null), 0);
}

export const metaScoreWithSynergy = models.metaScore;

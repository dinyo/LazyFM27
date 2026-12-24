import { computed, reactive, ref } from 'vue';
import { refreshPresetViews } from '../stores/state';
import original from '../presets/default_original.json';
import gkMod from '../presets/default_gk_mod.json';
import newMethod from '../presets/default_new_method.json';
import matchLab from '../presets/match_lab';
import direct from '../presets/default_direct.json';
import * as models from './models';

export type WeightSegment = { from: number; to: number; pts: number };
export type Synergy = {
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
    note: 'Default. Based on Match Lab studies 12 and 13b. MC and WM use estimated weights.',
    data: asPreset(matchLab),
  },
  {
    key: 'default_new_method',
    label: 'Default Method (Legacy)',
    note: 'Calibrated weights plus measured attribute-pair synergies.',
    data: asPreset(newMethod),
  },
  {
    key: 'default_original',
    label: 'FMArena Weight',
    note: 'Original measured goalkeeper weights with the standard outfield vector.',
    data: asPreset(original),
  },
  {
    key: 'default_gk_mod',
    label: 'FMArena - GK Calibrated',
    note: 'Goalkeeper weights rescaled with the 1.8x score calibration.',
    data: asPreset(gkMod),
  },
];
export const directPreset = asPreset(direct);

const STORAGE_KEY = 'fm27ms_meta_preset';
// Fingerprints of shipped JSON versions. Edited copies can share their name.
function originalMatchLab(raw: string): boolean {
  if (raw.length !== 5979 && raw.length !== 9936) return false;
  let hash = 0;
  for (const c of raw) hash = (31 * hash + c.charCodeAt(0)) | 0;
  return hash === 836320195 || hash === 411251214;
}
function readStored(): PresetData | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PresetData>;
    if (parsed?.name === 'FM27 Meta v2' || (parsed?.name === matchLab.name && originalMatchLab(raw))) {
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
  source: builtIns.find((b) => b.data.name === initial.name)?.key ?? 'custom',
});
export const activePreset = computed(() => current.data);
export const activeKey = computed(() => current.source);

export const presetBusy = ref(false);
export const presetError = ref('');

/** Install a preset, persist it and refresh every cached score. */
export async function applyPreset(data: PresetData, source = 'custom'): Promise<void> {
  if (presetBusy.value) return;
  presetBusy.value = true;
  presetError.value = '';
  try {
    const next = asPreset(data);
    const results = await window.api?.setDomainPreset?.(next);
    // Publish the revision only once the rows contain the new scores.
    if (results) models.applyDomainResults(results);
    models.applyMetaPreset(next);
    window.__lazyfmDomainPreset = next;
    current.data = next;
    current.source = source;
    refreshPresetViews();
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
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
/** Restore the shipped values of a built-in, discarding any local edits. */
export function resetBuiltIn(key: string): void {
  loadBuiltIn(key);
}
/** Call once at startup so models and the UI agree on the active preset. */
export function initPresets(): void {
  // loadSnapshot sends this preset to Go on startup.
  window.__lazyfmDomainPreset = current.data;
  models.applyMetaPreset(current.data);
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
  let total = 0;
  for (const s of list) {
    const keys = s.attributes || [];
    if (keys.length < 2) continue;
    const from = s.from ?? 12;
    const to = s.to ?? 16;
    if (to <= from) continue;
    const progress = (k: string) => {
      const v = p.attrs![k];
      return Number.isFinite(v) ? Math.max(0, Math.min(1, (v - from) / (to - from))) : 0;
    };
    total += Math.max(0, s.points || 0) * Math.min(...keys.map(progress));
  }
  return total;
}

export const metaScoreWithSynergy = models.metaScore;

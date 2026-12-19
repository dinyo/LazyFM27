import { computed, reactive } from 'vue';
import original from '../presets/default_original.json';
import gkMod from '../presets/default_gk_mod.json';
import newMethod from '../presets/default_new_method.json';
import metaV2 from '../presets/meta_v2';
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
  proficiency_baseline?: number;
  group_scale?: Record<string, number>;
  proficiency_test?: {
    points?: number;
    from?: number;
    to?: number;
    range?: number;
    segments?: WeightSegment[];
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
    key: 'default_meta_v2',
    label: 'FM27 Meta v2',
    note: 'Default. Position-specific weights and diminishing returns for selected attributes.',
    data: asPreset(metaV2),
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
function readStored(): PresetData | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Partial<PresetData>;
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

// The scoring engine lives in lib/models. Older builds may expose a different setter name,
// so bridge defensively without requiring a new export from that module.
const bridge = models as unknown as {
  applyMetaPreset?: (data: PresetData) => void;
  setMetaPreset?: (data: PresetData) => void;
  applyDomainResults?: (results: Record<string, Record<string, any>>) => void;
};
function pushToModels(data: PresetData) {
  if (typeof window !== 'undefined') {
    window.__lazyfmDomainPreset = data as unknown as Record<string, any>;
  }
  bridge.applyMetaPreset?.(data);
  bridge.setMetaPreset?.(data);
  if (typeof window !== 'undefined' && window.api?.setDomainPreset) {
    void window.api.setDomainPreset(data as unknown as Record<string, any>)
      .then((results) => bridge.applyDomainResults?.(results))
      .catch(() => {
        // The browser-only and legacy hosts use the local presentation fallback.
      });
  }
}

/** Install a preset, persist it and refresh every cached score. */
export function applyPreset(data: PresetData, source = 'custom'): void {
  current.data = asPreset(data);
  current.source = source;
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(current.data));
  } catch {
    /* storage unavailable */
  }
  pushToModels(current.data);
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
  pushToModels(current.data);
}

/** Pairwise synergy bonus from the active preset (clamped, saturating between from and to). */
export function synergyBonus(p: { attrs?: Record<string, number>; _metaGroup?: string | null }): number {
  const domain = (p as any)?._domain;
  const domainGroup = domain?.metaGroup ?? (p as any)?._metaGroup;
  const domainBonus = domain?.synergyByGroup?.[domainGroup];
  if (Number.isFinite(domainBonus)) return domainBonus;
  if (domain) return 0;
  const group = p?._metaGroup;
  const list = group ? current.data.synergies?.[group] : null;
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

/**
 * Synergy-aware meta scoring hook. `metaScore` in lib/models reads the active preset, so a
 * preset with synergies is already accounted for there; on builds whose scorer predates
 * preset bridging we add the pairwise bonus locally instead.
 */
export function metaScoreWithSynergy(p: any): number | null {
  const base = models.metaScore(p);
  if (base == null) return null;
  const modelsAppliesSynergy =
    typeof bridge.applyMetaPreset === 'function' || typeof bridge.setMetaPreset === 'function';
  return modelsAppliesSynergy ? base : base + synergyBonus(p);
}

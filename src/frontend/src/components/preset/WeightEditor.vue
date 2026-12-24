<script setup lang="ts">
import UiInput from '../ui/UiInput.vue';
import UiButton from '../ui/UiButton.vue';
import UiIcon from '../ui/UiIcon.vue';
import { computed, ref, watch } from 'vue';
import { Dialog } from '@vase-ui/vue/dialog';
import { Tabs } from '@vase-ui/vue/tabs';
import { activePreset, applyPreset, type PresetData, type WeightSegment } from '../../lib/presets';

const props = defineProps<{ open: boolean }>();
const emit = defineEmits<{ 'update:open': [value: boolean] }>();
const clone = (d: PresetData): PresetData => JSON.parse(JSON.stringify(d));
function freshDraft(): PresetData {
  const next = clone(activePreset.value);
  if (!next.proficiency_test) next.proficiency_test = { points: 6, range: 5 };
  return next;
}
const draft = ref<PresetData>(freshDraft());
watch(() => props.open, (v) => { if (v) { draft.value = freshDraft(); status.value = ''; } });

const groups = computed(() => Object.keys(draft.value.position_weights));
const tab = ref(groups.value[0] || 'GK');
const rows = computed(() => Object.entries(draft.value.position_weights[tab.value] || {}));
const status = ref('');
const label = (k: string) => k.replace(/([a-z])([A-Z])/g, '$1 $2');
const segs = (w: number | WeightSegment[]): WeightSegment[] => (Array.isArray(w) ? w : [{ from: 1, to: 20, pts: Number(w) || 0 }]);
function assign(attr: string, list: WeightSegment[]) {
  draft.value.position_weights[tab.value][attr] = list.length === 1 ? list[0].pts : list;
}
function edit(attr: string, fn: (list: WeightSegment[]) => void) {
  const list = segs(draft.value.position_weights[tab.value][attr]).map((s) => ({ ...s }));
  fn(list);
  assign(attr, list);
}
function setPts(attr: string, i: number, v: number) { edit(attr, (l) => { l[i].pts = v; }); }
function setFrom(attr: string, i: number, v: number) {
  edit(attr, (l) => {
    l[i].from = Math.max(1, Math.min(20, v || 1));
    l[0].to = 20;
    for (let j = 1; j < l.length; j++) l[j].to = l[j - 1].from;
  });
}
function addSeg(attr: string) {
  edit(attr, (l) => {
    const last = l[l.length - 1];
    if (last.from <= 1) return;
    l.push({ from: 1, to: last.from, pts: 0 });
  });
}
function removeSeg(attr: string, i: number) { edit(attr, (l) => { if (l.length > 1) l.splice(i, 1); }); }
function copyToOutfield() {
  if (tab.value === 'GK') return;
  for (const g of groups.value.filter((x) => x !== 'GK' && x !== tab.value))
    draft.value.position_weights[g] = JSON.parse(JSON.stringify(draft.value.position_weights[tab.value]));
  status.value = 'Weights copied to all outfield groups';
}
const prof = computed(() => draft.value.proficiency_test || { points: 6, range: 5 });
const json = () => JSON.stringify(draft.value, null, 2);
async function copy() {
  try { await navigator.clipboard.writeText(json()); status.value = 'JSON copied to clipboard'; }
  catch { status.value = 'Clipboard unavailable'; }
}
function download() {
  const url = URL.createObjectURL(new Blob([json()], { type: 'application/json' }));
  const a = document.createElement('a');
  a.href = url;
  a.download = `${draft.value.name || 'meta-preset'}.json`.replace(/\s+/g, '_');
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 5000);
}
function apply() { applyPreset(draft.value, 'custom'); emit('update:open', false); }
</script>

<template>
  <Dialog.Root :open="open" @update:open="emit('update:open', $event)">
    <Dialog.Portal>
      <Dialog.Backdrop class="fixed inset-0 z-40 bg-black/70" />
      <Dialog.Popup class="fixed left-1/2 top-1/2 z-50 flex max-h-[88vh] w-[min(780px,94vw)] -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-xl border border-slate-700 bg-slate-900 shadow-2xl">
        <div class="flex items-center justify-between border-b border-slate-700 px-5 py-3">
          <Dialog.Title class="text-sm font-bold text-slate-100">Edit weights — {{ draft.name }}</Dialog.Title>
          <Dialog.Close class="text-lg leading-none text-slate-500 hover:text-slate-200" aria-label="Close"><UiIcon name="x" /></Dialog.Close>
        </div>

        <p class="border-b border-slate-800 px-5 py-2 text-xs leading-relaxed text-slate-500">
          Score = Σ (attribute − {{ draft.baseline }}) × weight coefficient, plus proficiency and synergy terms from the active preset. Points are measured over a 38-match season.
        </p>

        <div class="flex items-center gap-3 border-b border-slate-800 px-5 py-2">
          <label class="flex items-center gap-1.5 text-xs text-slate-400">
            <template v-if="prof.segments?.length">
              Proficiency points
              <label v-for="segment in prof.by_group?.[tab] ?? prof.segments" :key="segment.from">
                {{ segment.from }}–{{ segment.to }}
                <UiInput v-model.number="segment.pts" type="number" step="any" class="w-20" />
              </label>
            </template>
            <template v-else>
              Proficiency points
              <UiInput type="number" step="0.5" :model-value="prof.points ?? 6" class="w-16 rounded border border-slate-700 bg-slate-950 px-1 py-0.5 text-slate-200" @update:model-value="prof.points = Number($event)" />
            </template>
          </label>
          <UiButton v-if="tab !== 'GK'" class="ml-auto rounded border border-slate-700 px-2 py-1 text-xs text-slate-400 hover:text-sky-300" @click="copyToOutfield">Copy to outfield</UiButton>
        </div>

        <Tabs.Root v-model="tab" class="flex min-h-0 flex-1 flex-col">
          <Tabs.List class="flex gap-1 overflow-x-auto border-b border-slate-800 px-5 py-2">
            <Tabs.Tab v-for="g in groups" :key="g" :value="g" class="rounded px-3 py-1 text-xs text-slate-500 outline-none aria-selected:bg-sky-500/20 aria-selected:text-sky-300">{{ g }}</Tabs.Tab>
          </Tabs.List>
          <div class="min-h-0 flex-1 overflow-y-auto px-5 py-2">
            <div v-for="g in groups" :key="g" v-show="tab === g">
              <div v-if="tab === g" class="grid grid-cols-4 gap-2 border-b border-slate-800 pb-1 text-xs uppercase text-slate-600">
                <span>Attribute</span><span class="text-right">Points</span><span>From → To</span><span />
              </div>
              <template v-if="tab === g">
                <div v-for="([attr, weight], ai) in rows" :key="attr" class="space-y-1">
                  <div v-for="(seg, si) in segs(weight)" :key="si" class="grid grid-cols-4 items-center gap-2 border-b border-slate-800/50 py-1 text-xs">
                    <span class="truncate text-slate-300" :title="attr">{{ si === 0 ? label(attr) : '' }}</span>
                    <UiInput type="number" step="0.5" :model-value="seg.pts" class="rounded border border-slate-700 bg-slate-950 px-1 py-0.5 text-right text-slate-200" @update:model-value="setPts(attr, si, Number($event))" />
                    <span class="flex items-center gap-1 text-slate-500">
                    <UiInput type="number" min="1" max="20" :model-value="seg.from" class="w-11 rounded border border-slate-700 bg-slate-950 px-1 py-0.5 text-slate-300" @update:model-value="setFrom(attr, si, Number($event))" />
                      → {{ seg.to }}
                    </span>
                    <UiButton class="text-slate-600 hover:text-rose-300" :disabled="segs(weight).length === 1" title="Remove segment" @click="removeSeg(attr, si)"><UiIcon name="x" /></UiButton>
                  </div>
                  <UiButton class="text-xs text-slate-600 hover:text-sky-300" @click="addSeg(attr)">+ segment</UiButton>
                  <div v-if="ai === rows.length - 1" class="h-1" />
                </div>
              </template>
            </div>
          </div>
        </Tabs.Root>

        <div class="flex flex-wrap items-center gap-2 border-t border-slate-700 px-5 py-3">
          <span class="mr-auto text-xs text-slate-500">{{ status }}</span>
          <UiButton class="rounded border border-slate-700 px-3 py-1.5 text-xs text-slate-400 hover:text-slate-200" @click="copy">Copy JSON</UiButton>
          <UiButton class="rounded border border-slate-700 px-3 py-1.5 text-xs text-slate-400 hover:text-slate-200" @click="download">Download JSON</UiButton>
          <UiButton class="rounded bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-emerald-500" @click="apply">Apply</UiButton>
          <Dialog.Close class="rounded border border-slate-700 px-3 py-1.5 text-xs text-slate-400 hover:text-slate-200">Cancel</Dialog.Close>
        </div>
      </Dialog.Popup>
    </Dialog.Portal>
  </Dialog.Root>
</template>

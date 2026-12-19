<script setup lang="ts">
import { Checkbox } from '@vase-ui/vue/checkbox';

withDefaults(defineProps<{ label?: string }>(), { label: 'Team group' });
const model = defineModel<string[]>({ default: () => ['first'] });

const GROUPS = [
  { key: 'first', label: 'First team' },
  { key: 'res', label: 'Reserves' },
  { key: 'youth', label: 'Youth' },
] as const;

function toggle(group: string, checked: boolean) {
  const set = new Set(model.value);
  if (checked) set.add(group);
  else {
    // Keep at least one group so analysis views stay populated.
    if (set.size <= 1 && set.has(group)) return;
    set.delete(group);
  }
  model.value = [...set];
}
</script>

<template>
  <div class="flex flex-wrap items-center gap-x-3 gap-y-1" role="group" aria-label="Team group">
    <span class="text-xs font-medium uppercase tracking-wide text-slate-400">{{ label }}</span>
    <label v-for="group in GROUPS" :key="group.key" class="inline-flex cursor-pointer items-center gap-1.5 text-xs text-slate-200">
      <Checkbox :model-value="model.includes(group.key)" class="h-3.5 w-3.5 rounded border border-slate-700 bg-slate-950 accent-emerald-400"
                @update:model-value="(value) => toggle(group.key, !!value)" />
      {{ group.label }}
    </label>
  </div>
</template>

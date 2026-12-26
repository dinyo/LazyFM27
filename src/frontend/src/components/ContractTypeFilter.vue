<script setup lang="ts">
import { CONTRACT_TYPE_OPTIONS } from '../lib/contractTypes';
import UiCheckbox from './ui/UiCheckbox.vue';

const model = defineModel<string[]>({ default: () => [] });

function toggle(value: string, checked: boolean) {
  model.value = checked ? [...model.value, value] : model.value.filter(v => v !== value);
}
</script>

<template>
  <fieldset class="flex flex-wrap gap-2">
    <legend class="text-slate-400">Contract (match any)</legend>
    <label v-for="option in CONTRACT_TYPE_OPTIONS" :key="option.value" class="flex cursor-pointer items-center gap-2 text-slate-300">
      <UiCheckbox :model-value="model.includes(option.value)" :aria-label="option.label"
        @update:model-value="toggle(option.value, $event === true)" />
      {{ option.label }}
    </label>
  </fieldset>
</template>

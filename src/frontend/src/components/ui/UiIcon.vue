<script setup lang="ts">
import { Icon } from '@iconify/vue';
import { iconsReady } from '../../lib/iconState';

withDefaults(
  defineProps<{
    name: string;
    size?: string | number;
    title?: string;
  }>(),
  { size: '1em', title: undefined },
);
</script>

<template>
  <Icon
    v-if="iconsReady"
    :key="iconsReady ? 'icons-ready' : 'icons-loading'"
    :icon="`tabler:${name}`"
    :width="size"
    :height="size"
    :aria-hidden="title ? undefined : true"
    :aria-label="title"
    class="inline-block shrink-0 align-middle"
  />
</template>

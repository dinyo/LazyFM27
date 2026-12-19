<script setup lang="ts">
withDefaults(
  defineProps<{
    accept?: string;
    ariaLabel?: string;
  }>(),
  { accept: undefined, ariaLabel: undefined },
);

const emit = defineEmits<{
  change: [event: Event];
}>();
</script>

<template>
  <input
    type="file"
    :accept="accept"
    :aria-label="ariaLabel"
    class="hidden"
    @change="emit('change', $event)"
  />
</template>

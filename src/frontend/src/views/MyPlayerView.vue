<script setup lang="ts">
import { onMounted } from 'vue';
import PlayersView from './PlayersView.vue';
import { state, applyFilters } from '../stores/state';

onMounted(() => {
  state.mode = 'myplayer';
  applyFilters();
});
</script>

<template>
  <PlayersView mode="myplayer" />
</template>

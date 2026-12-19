<script setup lang="ts">
import { clubLabel, isOnLoan } from '../lib/models';
const props = defineProps<{ player: any }>();
</script>

<template>
  <span v-if="isOnLoan(player)"><span class="text-sky-400">{{ player.club }}</span> / {{ player.ownerClub }}</span>
  <span v-else>{{ clubLabel(player) }}</span>
</template>

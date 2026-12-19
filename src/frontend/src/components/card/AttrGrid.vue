<script setup lang="ts">
import UiCheckbox from '../ui/UiCheckbox.vue';
import { computed, ref } from 'vue';
import { metaAttributeContribution, projectAttrs } from '../../lib/models';
import { state } from '../../stores/state';
import AttrRow from './AttrRow.vue';

const props = defineProps<{ player: any }>();

type Group = [string, string[]];
const OUTFIELD: Group[] = [
  ['Technical', ['Crossing', 'Dribbling', 'Finishing', 'FirstTouch', 'Heading', 'LongShots', 'Marking', 'Passing', 'Tackling', 'Technique']],
  ['Mental', ['Aggression', 'Anticipation', 'Bravery', 'Composure', 'Concentration', 'Decisions', 'Determination', 'Flair', 'Leadership', 'OffTheBall', 'Positioning', 'Teamwork', 'Vision', 'WorkRate']],
  ['Physical', ['Acceleration', 'Agility', 'Balance', 'JumpingReach', 'NaturalFitness', 'Pace', 'Stamina', 'Strength']],
  ['Set pieces', ['Corners', 'FreeKicks', 'PenaltyTaking', 'LongThrows']],
];
const GK: Group[] = [
  ['Goalkeeping', ['AerialReach', 'CommandOfArea', 'Communication', 'Eccentricity', 'FirstTouch', 'Handling', 'Kicking', 'OneOnOnes', 'Passing', 'Punching', 'Reflexes', 'RushingOut', 'Throwing', 'Technique']],
  ['Mental', OUTFIELD[1][1]],
  ['Physical', OUTFIELD[2][1]],
];
const HIDDEN: Group = ['Hidden', ['Consistency', 'ImportantMatches', 'Versatility', 'InjuryProneness', 'Dirtiness']];
const PERSONALITY: Group = ['Personality', ['Ambition', 'Professionalism', 'Loyalty', 'Pressure', 'Temperament', 'Sportsmanship', 'Adaptability', 'Controversy']];

const showPot = ref(false);
const canProject = computed(() => !state.hideCapa && (props.player?.pa ?? 0) > (props.player?.ca ?? 0));
const projected = computed(() => (showPot.value && canProject.value ? projectAttrs(props.player) : null));
const groups = computed<Group[]>(() => (props.player?.pos === 'GK' ? GK : OUTFIELD));
const label = (key: string) => key.replace(/([a-z])([A-Z])/g, '$1 $2');
const attrs = computed(() => props.player?.attrs ?? {});
const value = (key: string) => projected.value?.[key] ?? attrs.value[key] ?? props.player?.[key.toLowerCase()];
const existing = (keys: string[]) => keys.filter((k) => value(k) != null && Number(value(k)) > 0);
const groupByTitle = (title: string): Group | null => groups.value.find(([name]) => name === title) ?? null;
const hidden = computed<Group | null>(() => [HIDDEN[0], existing(HIDDEN[1])] as Group);
const personality = computed<Group | null>(() => {
  const keys = PERSONALITY[1].filter((k) => Number(props.player?.[k.toLowerCase()]) > 0);
  return keys.length ? [PERSONALITY[0], keys] : null;
});
const areas = computed(() => [
  {
    slot: 'left',
    groups: [groups.value[0], groupByTitle('Physical'), !state.hideCapa ? hidden.value : null].filter(Boolean) as Group[],
  },
  {
    slot: 'right',
    groups: [groupByTitle('Mental'), groupByTitle('Set pieces'), personality.value].filter(Boolean) as Group[],
  },
]);
const contribution = (key: string) => (state.hideMeta ? null : metaAttributeContribution(props.player, key, value(key)));
</script>

<template>
  <div v-if="Object.keys(attrs).length" class="space-y-4 pb-4">
    <label v-if="canProject" class="mb-1 flex items-center gap-2 px-1 py-1 text-xs text-slate-200">
      <UiCheckbox v-model="showPot" aria-label="Show estimated potential" />
      Show estimated potential
    </label>

    <div class="grid grid-cols-1 gap-x-4 gap-y-4 sm:grid-cols-2">
      <div
        v-for="area in areas"
        :key="area.slot"
        class="min-w-0 space-y-4"
      >
        <section v-for="[title, keys] in area.groups" :key="title" class="space-y-1.5">
          <h3 class="border-b border-slate-700 pb-1 text-xs font-semibold text-emerald-300">{{ title }}</h3>
          <AttrRow
            v-for="(k, i) in existing(keys)"
            :key="k"
            :label="label(k)"
            :value="value(k)"
            :contribution="contribution(k)"
            :inverse="title === 'Hidden' && (k === 'InjuryProneness' || k === 'Dirtiness')"
            :odd="i % 2 === 1"
          />
        </section>
      </div>
    </div>
  </div>
</template>

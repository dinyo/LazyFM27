<script setup lang="ts">
import UiButton from './ui/UiButton.vue';
import UiIcon from './ui/UiIcon.vue';
// Active filter chips shown above the table. Each chip knows how to reset its
// own slice of `state.filters` in place; the sidebar watches the store and
// syncs its local inputs from there, so no direct sidebar coupling is needed.
import { computed } from 'vue';
import { nationOptions } from '../lib/nationGroups';
import { CONTRACT_TYPE_OPTIONS } from '../lib/contractTypes';
import { applyFilters, resetFilters, state } from '../stores/state';

interface Chip {
  key: string;
  label: string;
  clear: () => void;
}

const f = state.filters;
const remoteTotal = computed(() => window.api?.host === 'wails' && !!window.api?.queryRows);

function apply(): void {
  applyFilters();
}

/** A min/max range chip, hidden while both bounds sit at their defaults. */
function range(
  key: string,
  label: string,
  value: { min: number | null; max: number | null },
  defMin: number | null,
  defMax: number | null,
  reset: () => void,
): Chip | null {
  if (value.min === defMin && value.max === defMax) return null;
  const min = value.min !== defMin ? String(value.min) : '…';
  const max = value.max !== defMax ? String(value.max) : '…';
  return { key, label: `${label} ${min}–${max}`, clear: reset };
}

const chips = computed<Chip[]>(() => {
  const out: Chip[] = [];
  const push = (chip: Chip | null) => {
    if (chip) out.push(chip);
  };

  if (f.search.trim()) {
    out.push({
      key: 'search',
      label: `Search: "${f.search.trim()}"`,
      clear: () => {
        f.search = '';
      },
    });
  }

  if (state.metaViewPos) {
    out.push({
      key: 'metaViewPos',
      label: `Meta position: ${state.metaViewPos}`,
      clear: () => {
        state.metaViewPos = null;
        f.syncMetaFromPosition = false;
      },
    });
  }

  if (f.pos.length) {
    out.push({
      key: 'pos',
      label: `Position: ${f.pos.join(', ')}`,
      clear: () => {
        f.pos = [];
        if (f.syncMetaFromPosition) state.metaViewPos = null;
      },
    });
  }

  if (f.pos.length && f.posMinProf !== 15) {
    out.push({
      key: 'posMinProf',
      label: `Min. proficiency ${f.posMinProf}`,
      clear: () => {
        f.posMinProf = 15;
      },
    });
  }

  push(range('age', 'Age', { min: f.ageMin, max: f.ageMax }, 0, 99, () => {
    f.ageMin = 0;
    f.ageMax = 99;
  }));
  push(range('ca', 'CA', { min: f.caMin, max: f.caMax }, 0, 999, () => {
    f.caMin = 0;
    f.caMax = 999;
  }));
  push(range('pa', 'PA', { min: f.paMin, max: f.paMax }, 0, 999, () => {
    f.paMin = 0;
    f.paMax = 999;
  }));
  push(range('meta', 'Meta', { min: f.metaMin, max: f.metaMax }, null, null, () => {
    f.metaMin = null;
    f.metaMax = null;
  }));
  push(range('metaPa', 'PA Meta', { min: f.metaPaMin, max: f.metaPaMax }, null, null, () => {
    f.metaPaMin = null;
    f.metaPaMax = null;
  }));

  if (f.nat.trim()) {
    out.push({
      key: 'nat',
      label: `Nationality: ${f.nat.trim()}`,
      clear: () => {
        f.nat = '';
      },
    });
  }
  if (f.div.trim()) {
    out.push({
      key: 'div',
      label: `Division: ${f.div.trim()}`,
      clear: () => {
        f.div = '';
      },
    });
  }

  for (const { key, label } of nationOptions) {
    if (f[key]) out.push({ key, label, clear: () => { f[key] = false; } });
  }

  if (f.gender) {
    out.push({
      key: 'gender',
      label: f.gender === 'm' ? 'Men' : 'Women',
      clear: () => {
        f.gender = '';
      },
    });
  }

  if (f.transferStatus) {
    const label =
      f.transferStatus === 'sale' ? 'For sale' : f.transferStatus === 'loan' ? 'For loan' : 'Listed or loan';
    out.push({
      key: 'transferStatus',
      label,
      clear: () => {
        f.transferStatus = '';
      },
    });
  }

  if (f.interestInTransfer) out.push({ key: 'interestInTransfer', label: 'Interest in Transfer', clear: () => { f.interestInTransfer = false; } });
  if (f.interestInLoan) out.push({ key: 'interestInLoan', label: 'Interest in Loan', clear: () => { f.interestInLoan = false; } });
  if (f.gameInterest) {
    out.push({
      key: 'gameInterest',
      label: `Interest: ${f.gameInterest}`,
      clear: () => {
        f.gameInterest = '';
      },
    });
  }

  const selected = CONTRACT_TYPE_OPTIONS.filter(option => f.contractTypes?.includes(option.value));
  if (selected.length) {
    out.push({
      key: 'contractTypes',
      label: selected.map(option => option.label).join(' OR '),
      clear: () => { f.contractTypes = []; },
    });
  }
  if (f.contract === 'free') {
    out.push({
      key: 'contract',
      label: 'Free agent',
      clear: () => {
        f.contract = '';
      },
    });
  }
  const expiry = f.contractExpiry || (f.contract?.startsWith('exp') ? f.contract : '');
  const expiryLabels: Record<string, string> = {
    expired: 'Contract expired',
    exp1: 'Contract ≤ 1 month',
    exp3: 'Contract ≤ 3 months',
    exp6: 'Contract ≤ 6 months',
    exp12: 'Contract ≤ 12 months',
  };
  if (expiryLabels[expiry]) {
    out.push({
      key: 'contractExpiry',
      label: expiryLabels[expiry],
      clear: () => {
        f.contractExpiry = '';
        if (f.contract?.startsWith('exp')) f.contract = '';
      },
    });
  }

  if (f.myClubOnly) {
    out.push({
      key: 'myClubOnly',
      label: 'My club',
      clear: () => {
        f.myClubOnly = false;
      },
    });
  }
  if (f.loanStatus) {
    out.push({
      key: 'loanStatus',
      label: f.loanStatus === 'loan' ? 'On loan' : 'Not on loan',
      clear: () => {
        f.loanStatus = '';
      },
    });
  }

  if (f.shortlistOnly) {
    out.push({
      key: 'shortlistOnly',
      label: 'Shortlisted only',
      clear: () => {
        f.shortlistOnly = false;
      },
    });
  }

  if (f.listedOnly) {
    out.push({
      key: 'listedOnly',
      label: 'Listed only',
      clear: () => {
        f.listedOnly = false;
      },
    });
  }

  if (f.freeOnly) {
    out.push({
      key: 'freeOnly',
      label: 'Free agents only',
      clear: () => {
        f.freeOnly = false;
      },
    });
  }

  if (f.newOnly && !state.hideCapa && state.mode !== 'staff' && state.hist) {
    out.push({
      key: 'newOnly',
      label: 'Only new players',
      clear: () => {
        f.newOnly = false;
      },
    });
  }

  if ((f.growthMin != null || f.growthMax != null) && !state.hideCapa && state.mode !== 'staff' && state.hist) {
    out.push({
      key: 'growth',
      label: `Growth ${f.growthMin ?? '…'}–${f.growthMax ?? '…'}`,
      clear: () => {
        f.growthMin = null;
        f.growthMax = null;
      },
    });
  }

  if (state.mode === 'staff' && f.recruitableOnly) {
    out.push({
      key: 'recruitableOnly',
      label: 'Recruitable only',
      clear: () => {
        f.recruitableOnly = false;
      },
    });
  }

  if (f.staffRole) {
    out.push({
      key: 'staffRole',
      label: f.staffRole,
      clear: () => {
        f.staffRole = '';
      },
    });
  }

  return out;
});

function clearChip(chip: Chip): void {
  chip.clear();
  apply();
}

function clearAll(): void {
  resetFilters();
}
</script>

<template>
  <div class="flex flex-wrap items-center gap-1.5 text-xs">
    <span class="rounded-full border border-emerald-400/40 bg-emerald-400/10 px-2.5 py-0.5 font-semibold text-emerald-300">
      {{ (remoteTotal ? (state.remoteTotals[state.mode] ?? 0) : state.filtered.length).toLocaleString() }} results
    </span>
    <UiButton
      v-for="chip in chips"
      :key="chip.key"
      type="button"
      class="flex items-center gap-1 rounded-full border border-slate-700 bg-slate-900 px-2 py-0.5 text-slate-300 transition hover:bg-white/5 hover:text-slate-100"
      :title="`Clear ${chip.label}`"
      @click="clearChip(chip)"
    >
      <span>{{ chip.label }}</span>
      <UiIcon name="x" class="text-slate-500" />
    </UiButton>
    <UiButton
      v-if="chips.length"
      type="button"
      class="rounded-full border border-rose-400/40 bg-rose-400/10 px-2.5 py-0.5 font-semibold text-rose-300 transition hover:bg-rose-400/20 hover:text-rose-200"
      title="Clear all filters"
      @click="clearAll"
    >
      Clear all
    </UiButton>
  </div>
</template>

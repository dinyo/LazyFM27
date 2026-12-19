import type { Column } from '../components/DataTable.vue';
import { state } from '../stores/state';

import { trialLabel } from './interest';

export const trialColumn: Column = {
  key: 'interest',
  label: 'Interest (est.)',
  width: 180,
  format: (_, row) => {
    const result = state.interestTrials.get(row.id);
    return trialLabel(result?.[state.interestKind]);
  },
  sortValue: row => {
    const result = state.interestTrials.get(row.id);
    const value = state.interestKind === 'loan' ? result?.loan : result?.transfer;
    if (value === 'Below -10000') return -10001;
    return value?.startsWith('Passed ') ? Number(value.slice(7)) : null;
  },
};

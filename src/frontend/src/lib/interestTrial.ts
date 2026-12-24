import type { Column } from '../components/DataTable.vue';
import { state } from '../stores/state';

import { trialLabel } from './interest';

function interestColumn(kind: 'transfer' | 'loan', label: string): Column {
  return {
    key: `${kind}Interest`,
    label,
    width: 180,
    format: (_, row) => trialLabel(state.interestTrials.get(row.id)?.[kind]),
    sortValue: row => {
      const value = state.interestTrials.get(row.id)?.[kind];
      if (value === 'Below -10000') return -10001;
      return value?.startsWith('Passed ') ? Number(value.slice(7)) : null;
    },
  };
}

export const interestColumns = [
  interestColumn('transfer', 'Transfer Interest'),
  interestColumn('loan', 'Loan Interest'),
];

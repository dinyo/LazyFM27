export const NON_CONTRACT = 'non-contract';
export const CONTRACT_TYPE_OPTIONS = [
  { value: 'expired', label: 'Expired' },
  { value: NON_CONTRACT, label: 'Non-contract' },
];

interface ContractFilters {
  contract?: string;
  contractExpiry?: string;
  contractTypes?: string[];
}

export function contractExpiryDraft(filters: ContractFilters): string {
  const expiry = filters.contractExpiry || (filters.contract?.startsWith('exp') ? filters.contract : '');
  if (expiry === 'exp1' || expiry === 'exp3') return 'exp6';
  return expiry || '';
}

export function contractTypesDraft(filters: ContractFilters): string[] {
  return supportedContractTypes(filters.contractTypes);
}

export function supportedContractTypes(values: string[] | undefined): string[] {
  return CONTRACT_TYPE_OPTIONS.map(o => o.value).filter(value => Array.isArray(values) && values.includes(value));
}

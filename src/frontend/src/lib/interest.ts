// Provisional cutoffs derived from the controlled transfer sample.
export const interestLevels = ['Not interested', 'Low interest', 'Persuadable', 'Interested'];

export function trialLabel(value?: string): string {
  if (!value) return 'Not read';
  if (value === 'Below -10000') return interestLevels[0];
  if (value === 'Already at club') return value;
  if (!/^Passed (-10000|-2000|0|5000|10000|30000)$/.test(value)) return 'Unavailable';
  const threshold = Number(value.slice(7));
  return interestLevels[threshold >= 10000 ? 3 : threshold >= 5000 ? 2 : 1];
}

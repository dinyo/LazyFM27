import groups from './nationGroups.json' with { type: 'json' };

export const nationOptions = [
  { key: 'euOnly', label: 'EU/EEA only', title: 'European Union and European Economic Area' },
  { key: 'ukIrelandOnly', label: 'UK & Ireland only', title: groups.ukIrelandOnly.slice(5, 10).join(', ') },
  { key: 'overseasOnly', label: 'Overseas Territories Act', title: groups.overseasOnly.slice(7, 14).join(', ') },
] as const;

export function selectedNations(filters: Record<keyof typeof groups, boolean>) {
  const selected = new Set<string>();
  for (const key of Object.keys(groups) as (keyof typeof groups)[]) {
    if (filters[key]) for (const value of groups[key]) selected.add(value.toLowerCase());
  }
  const matches = (value: unknown) => selected.has(String(value).trim().toLowerCase());
  return (p: any) => !selected.size || matches(p.natId) ||
    (Array.isArray(p.natIds) && p.natIds.some(matches)) ||
    (Array.isArray(p.nat) && p.nat.some(matches));
}

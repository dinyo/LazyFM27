export const nationGroups: Record<string, string[]> = {
  "ukIrelandOnly": [
    "765",
    "793",
    "801",
    "785",
    "789",
    "England",
    "Scotland",
    "Wales",
    "Northern Ireland",
    "Ireland",
    "Republic of Ireland",
    "N. Ireland"
  ],
  "overseasOnly": [
    "129514",
    "363",
    "129517",
    "365",
    "214394",
    "129520",
    "129526",
    "Anguilla",
    "Bermuda",
    "British Virgin Islands",
    "Cayman Islands",
    "Gibraltar",
    "Montserrat",
    "Turks & Caicos Islands",
    "Turks and Caicos Islands",
    "British Virgin Is.",
    "Turks and Caicos Is.",
    "Cayman Is."
  ]
};

export const nationOptions = [
  { key: 'euOnly', label: 'EU/EEA only', title: 'European Union and European Economic Area' },
  { key: 'ukIrelandOnly', label: 'UK & Ireland only', title: nationGroups.ukIrelandOnly.slice(5, 10).join(', ') },
  { key: 'overseasOnly', label: 'Overseas Territories Act', title: nationGroups.overseasOnly.slice(7, 14).join(', ') },
] as const;

export function selectedNations(filters: Record<string, boolean>) {
  const selected = new Set<string>();
  for (const key of Object.keys(nationGroups)) {
    if (filters[key]) for (const value of nationGroups[key]) selected.add(value.toLowerCase());
  }
  const matches = (value: unknown) => selected.has(String(value).trim().toLowerCase());
  return (p: any) => !selected.size || matches(p.natId) ||
    (Array.isArray(p.natIds) && p.natIds.some(matches)) ||
    (Array.isArray(p.nat) && p.nat.some(matches));
}

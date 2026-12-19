// Type declarations for the shared plain-JS filter predicates (see filters.js).
export function passesShortlistFilter(
  shortlistOnly: boolean,
  shortlist: { has(id: number): boolean } | null | undefined,
  id: unknown,
): boolean;

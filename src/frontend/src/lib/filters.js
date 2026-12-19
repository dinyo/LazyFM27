// Plain-JS filter predicates shared by the store and the Node tests.
/** True when a row passes the "shortlisted only" switch. */
export function passesShortlistFilter(shortlistOnly, shortlist, id) {
  if (!shortlistOnly) return true;
  return !!(shortlist && typeof shortlist.has === 'function' && shortlist.has(Number(id)));
}

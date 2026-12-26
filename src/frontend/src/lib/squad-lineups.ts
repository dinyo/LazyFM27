import { findOptimalLineup, indexPositionScores, type Player, type Slot } from './bestxi';
import { isOnLoan } from './models';

export function squadLineupPositions(players: Player[], formation: Slot[], threshold: number) {
  const eligible = players.filter((player) => !isOnLoan(player));
  const scores = indexPositionScores(eligible, 'meta');
  const primary = new Map<string, string>();
  const backup = new Map<string, string>();
  const first = findOptimalLineup(eligible, formation, scores, threshold);
  for (const slot of first.lineup) {
    if (slot.player) primary.set(String(slot.player.id), slot.pos);
  }
  const remaining = eligible.filter((player) => !primary.has(String(player.id)));
  const second = findOptimalLineup(remaining, formation, scores, threshold);
  for (const slot of second.lineup) {
    if (slot.player) backup.set(String(slot.player.id), slot.pos);
  }
  return { primary, backup };
}

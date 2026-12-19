import { teamGroup } from './models';

function normalizedName(value: unknown): string {
  return String(value || '').trim().toLocaleLowerCase();
}

function matchesClub(player: any, meta: Record<string, any>): boolean {
  const clubId = Number(meta.myClubId);
  if (Number.isSafeInteger(clubId) && clubId > 0) {
    const playerClubIds = [player.clubId, player.ownerClubId]
      .map(Number)
      .filter((id) => Number.isSafeInteger(id) && id > 0);
    if (playerClubIds.length) return playerClubIds.includes(clubId);
  }

  const myClub = normalizedName(meta.myClub);
  return Boolean(myClub && (
    normalizedName(player.club) === myClub ||
    normalizedName(player.ownerClub) === myClub
  ));
}

/** Keep only the manager's club players in the selected squad groups. */
export function myClubPlayers(
  players: any[],
  meta: Record<string, any>,
  selectedTeams: string[],
): any[] {
  const teams = new Set(selectedTeams);
  const own = players.filter((player) => matchesClub(player, meta));
  const hasKnownTeam = own.some((player) => teamGroup(player) !== null);
  return own.filter((player) => {
    const group = teamGroup(player);
    // Older dumps may omit teamType for every squad member. Treat that
    // dataset as a first-team list instead of making My Player appear empty.
    if (group === null && !hasKnownTeam) return teams.has('first');
    return group !== null && teams.has(group);
  });
}

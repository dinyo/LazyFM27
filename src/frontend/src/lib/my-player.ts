import { teamGroup } from './models';

function normalizedName(value: unknown): string {
  return String(value || '').trim().toLocaleLowerCase();
}

function matchesClub(player: any, meta: Record<string, any>, genderOverride?: number | null): boolean {
  const gender = genderOverride === undefined ? meta.myClubGender : genderOverride;
  if (gender != null && Number(player.gender || 0) !== Number(gender)) return false;
  const clubId = Number(meta.myClubId);
  if (Number.isSafeInteger(clubId) && clubId > 0) {
    const playerClubIds = [player.clubId, player.ownerClubId]
      .map(Number)
      .filter((id) => Number.isSafeInteger(id) && id > 0);
    if (playerClubIds.includes(clubId)) return true;
    if (playerClubIds.length && genderOverride === undefined) return false;
  }

  const myClub = normalizedName(meta.myClub);
  return Boolean(myClub && (
    normalizedName(player.club) === myClub || normalizedName(player.ownerClub) === myClub
  ));
}

/** Keep only the manager's club players in the selected squad groups. */
export function myClubPlayers(
  players: any[],
  meta: Record<string, any>,
  selectedTeams: string[],
  genderOverride?: number | null,
): any[] {
  const teams = new Set(selectedTeams);
  const own = players.filter((player) => matchesClub(player, meta, genderOverride));
  const hasKnownTeam = own.some((player) => squadTeamGroup(player, meta) !== null);
  return own.filter((player) => {
    const group = squadTeamGroup(player, meta);
    // Older dumps may omit teamType for every squad member. Treat that
    // dataset as a first-team list instead of making My Player appear empty.
    if (group === null && !hasKnownTeam) return teams.has('first');
    return group !== null && teams.has(group);
  });
}

export function squadTeamGroup(player: any, meta: Record<string, any>): string | null {
  if (player.isYouth === true) return 'youth';
  const loanedOut = player.ownerClub && normalizedName(player.ownerClub) === normalizedName(meta.myClub) &&
    normalizedName(player.club) !== normalizedName(player.ownerClub);
  return loanedOut && player.ownerTeamType != null ? teamGroup(player.ownerTeamType) : teamGroup(player);
}

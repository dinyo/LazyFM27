// FM 27.2.1 PlayingTimeHappinessLongText, game_plugin.dll RVA 0x19d3bb1.
// Score bands only: the full sentence also depends on recent matches.
function label(score: number): string {
  if (score >= 75) return 'Delighted';
  if (score >= 50) return 'Very happy';
  if (score >= 21) return 'Happy';
  if (score >= -19) return 'Satisfied';
  if (score >= -29) return 'Concerned';
  if (score >= -39) return 'Unhappy';
  return 'Alienated';
}

export function fmtPlayingTime(value: unknown, status?: unknown): string {
  const text = String(value ?? '').trim();
  if (!text || text === 'unavailable') return '–';
  const score = playingTimeScore(value);
  if (score == null) {
    if (/^-?\d+$/.test(text)) return '–';
    return String(status && status !== 'unavailable' ? status : text);
  }
  return `${label(score)} (${score})`;
}

export function playingTimeScore(value: unknown): number | null {
  const text = String(value ?? '').trim();
  if (!/^-?\d+$/.test(text)) return null;
  const score = Number(text);
  return score >= -100 && score <= 100 ? score : null;
}

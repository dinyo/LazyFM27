export type Squad = 'First Team' | 'Reserve' | 'Youth';

const individual = 'Individual Development';
const shape = 'In Possession Shape';
const trap = 'Pressing Trap';
// FM-Arena: ZaZ 2.0 (post 80) and Troodon stages 1, 2A, 2B (post 1650).
// Monday to Sunday for a Saturday match; match days always retain FM's actual slots.
const rest = [300, 300, 300];
const physical = [303, 200, 301];
const light = [200, 301, 300];
const attack = [228, 231, 301];
const youth = [physical, attack, [200, 235, 301], physical, light, rest, rest];
const reserve = [physical, attack, physical, [229, 235, 301], physical, rest, rest];
const bTeam = [physical, [201, 202, 301], [200, 200, 301], physical, light, rest, rest];
const inSeason = [[303, 6, 4], [201, 6, 4], rest, rest, [2, 3, 3], rest, rest];
const preSeason = [[303, 6, 4], [201, 6, 4], [3, 6, 4], [3, 6, 4], [2, 6, 4], rest, rest];

function dayNumber(date: string) {
  const ms = Date.parse(date + 'T00:00:00Z');
  if (!/^\d{4}-\d\d-\d\d$/.test(date) || !Number.isFinite(ms) ||
      new Date(ms).toISOString().slice(0, 10) !== date)
    throw new Error(`Invalid date: ${date}. Use YYYY-MM-DD.`);
  return ms / 86400000;
}

export function defaultTrainingEnd(start: string, fixtures: string[]) {
  const first = dayNumber(start);
  const month = Number(start.slice(5, 7));
  const seasonYear = Number(start.slice(0, 4)) + (month >= 6 ? 1 : 0);
  let end = dayNumber(`${seasonYear}-05-31`);
  for (const fixture of fixtures) {
    const day = dayNumber(fixture);
    if (day >= first && day - first < 366) end = Math.max(end, day);
  }
  return new Date(end * 86400000).toISOString().slice(0, 10);
}

const sessionNames: Record<number, string> = {
  0: 'Passing Style', 1: 'Build Up', 2: 'Chance Creation', 3: shape,
  4: 'Line of Engagement', 5: 'Pressing Intensity', 6: trap, 7: 'Out Of Possession Shape',
  100: 'Press Avoidance', 101: 'Ball Progression', 102: 'Final Third', 103: 'Defensive Block',
  104: 'Defensive Positioning', 105: 'Defensive Engagement', 106: 'Corners', 107: 'Free Kicks', 108: 'Penalties',
  200: individual, 201: 'Attacking Ball Work', 202: 'Defensive Ball Work', 203: 'Possession Ball Work',
  228: 'Attacking Shadow Play', 229: 'Defensive Shadow Play', 231: 'Chance Conversion', 235: 'Transition – Restrict',
  300: 'Rest', 301: 'Recovery', 302: 'Light Conditioning', 303: 'Conditioning', 304: 'Heavy Conditioning',
  400: 'Team Bonding', 401: 'Community Outreach', 402: 'Travel', 500: 'Match',
};

export function planTraining(squad: Squad, start: string, fixtures: string[], seniorB = false,
    calendar?: Record<string, number[]>, end?: string, preseason = false) {
  const first = dayNumber(start);
  const length = end ? dayNumber(end) - first + 1 : 28;
  if (length < 1 || length > 366) throw new Error('Choose a range of 1 to 366 days.');
  const matches = new Set(fixtures.map(dayNumber));
  for (const [date, slots] of Object.entries(calendar ?? {}))
    if (slots.includes(500)) matches.add(dayNumber(date));
  return Array.from({length}, (_, i) => {
    const n = first + i;
    const date = new Date(n * 86400000).toISOString().slice(0, 10);
    const slots = calendar?.[date];
    const current = slots?.map(id => sessionNames[id] ?? `#${id}`);
    const locked = calendar && (!slots || slots.length !== 3 || slots.some(id => id > 304));
    const match = matches.has(n);
    const weekday = (n + 3) % 7;
    const games = Array.from({length: 7}, (_, j) => n - weekday + j).filter(d => matches.has(d));
    const anchor = games.at(-1) ?? n - weekday + 5;
    const template = squad === 'First Team' ? (preseason && i < 28 ? preSeason : inSeason)
      : squad === 'Youth' ? youth : seniorB ? bTeam : games.length >= 2 ? youth : reserve;
    const row = template[(n - anchor + 12) % 7];
    const to = matches.has(n - 1) ? rest :
      games.length >= 2 && matches.has(n + 1) && row[0] === 303 ? light : row;
    const planned: string[] = match ? ['Match'] : locked ? ['Keep existing schedule'] :
      to.map(id => sessionNames[id]);
    const change = slots && !locked && !match && to.some((id, i) => id !== slots[i])
      ? {date, from: slots, to: [...to]} : undefined;
    return {date, current, sessions: planned, change};
  });
}

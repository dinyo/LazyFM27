export type Squad = 'First Team' | 'Reserve' | 'Youth';

const individual = 'Individual Development';
const shape = 'In Possession Shape';
const trap = 'Pressing Trap';
const development = ['Attacking Shadow Play', 'Chance Conversion', 'Transition – Restrict'];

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
  228: development[0], 231: development[1], 235: development[2],
  300: 'Rest', 301: 'Recovery', 302: 'Light Conditioning', 303: 'Conditioning', 304: 'Heavy Conditioning',
  400: 'Team Bonding', 401: 'Community Outreach', 402: 'Travel', 500: 'Match',
};

export function planTraining(squad: Squad, start: string, fixtures: string[], seniorB = false,
    calendar?: Record<string, number[]>, end?: string) {
  const first = dayNumber(start);
  const length = end ? dayNumber(end) - first + 1 : 28;
  if (length < 1 || length > 366) throw new Error('Choose a range of 1 to 366 days.');
  const matches = new Set(fixtures.map(dayNumber));
  for (const [date, slots] of Object.entries(calendar ?? {}))
    if (slots.includes(500)) matches.add(dayNumber(date));
  const senior = squad === 'First Team';
  const youth = squad === 'Youth';
  const drills = squad === 'Reserve' && seniorB
    ? ['Attacking Ball Work', 'Defensive Ball Work'] : development;
  let drill = 0;
  let lastPhysical = -Infinity;
  const days = Array.from({length}, (_, i) => {
    const n = first + i;
    const date = new Date(n * 86400000).toISOString().slice(0, 10);
    const slots = calendar?.[date];
    const current = slots?.map(id => sessionNames[id] ?? `#${id}`);
    const locked = calendar && (!slots || slots.length !== 3 || slots.some(id => id > 304));
    const match = matches.has(n);
    const recovery = matches.has(n - 1);
    const before = matches.has(n + 1);
    const load = Array.from({length: 7}, (_, j) => n + j - 3).filter(d => matches.has(d)).length;
    const capacity = locked || match || recovery || (before && load >= 2) ? 0 : before || load >= 2 ? 1 : 2;
    return {n, date, current, locked, match, capacity, load, sessions: [] as string[]};
  });

  for (let i = 0; i < days.length; i += 7) {
    const week = days.slice(i, i + 7);
    const games = week.filter(d => d.match).length;
    let physical = games >= 2 ? 0 : senior ? 1 : youth ? 2 : 3;
    for (const day of week) {
      if (physical && day.capacity === 2 && day.load < 2 &&
          !matches.has(day.n + 2) && day.n - lastPhysical >= 2) {
        day.sessions.push('Conditioning');
        lastPhysical = day.n;
        physical--;
      }
    }
    const queue = senior
      ? [shape, trap, 'Line of Engagement', 'Chance Creation', individual, shape, trap, individual]
      : [individual, '', individual, '', individual, '', youth ? individual : ''];
    // Fill full training days first. Leave light days free when targets are met.
    for (const capacity of [2, 1]) {
      for (const day of week) {
        if (day.capacity !== capacity) continue;
        while (queue.length && day.sessions.length < capacity) {
          const session = queue.shift();
          day.sessions.push(session || drills[drill++ % drills.length]);
        }
      }
    }
  }
  return days.map(({date, current, locked, match, sessions}) => {
    const planned: string[] = match ? ['Match'] : locked ? ['Keep existing schedule'] :
      [...sessions, ...Array(3 - sessions.length).fill('Rest')];
    const from = calendar?.[date];
    const to = planned.map(name => Number(Object.keys(sessionNames).find(id => sessionNames[+id] === name)));
    const change = from && !locked && !match && to.every(Number.isInteger) &&
      to.some((id, i) => id !== from[i]) ? {date, from, to} : undefined;
    return {date, current, sessions: planned, change};
  });
}

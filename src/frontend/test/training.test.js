import test from 'node:test';
import assert from 'node:assert/strict';
import { defaultTrainingEnd, planTraining } from '../src/lib/training.ts';

const start = '2027-01-01';
const rest = ['Rest', 'Rest', 'Rest'];

test('default training end reaches May even when Reserve fixtures finish early', () => {
  assert.equal(defaultTrainingEnd('2026-09-05', ['2027-03-21']), '2027-05-31');
  assert.equal(defaultTrainingEnd('2026-09-05', ['2027-05-30']), '2027-05-31');
  assert.equal(defaultTrainingEnd('2026-09-05', []), '2027-05-31');
  assert.equal(defaultTrainingEnd('2026-09-05', ['2027-06-13']), '2027-06-13');
});

test('season spans year boundary, protects late fixtures and can be reapplied', () => {
  const first = '2026-09-06';
  const end = '2027-05-30';
  const matches = ['2027-05-24', end];
  const dates = planTraining('First Team', first, matches, false, undefined, end);
  assert.equal(dates.length, 267);
  assert.equal(dates.at(-1).date, end);
  assert.deepEqual(dates.at(-1).sessions, ['Match']);
  assert.deepEqual(dates.at(-6).sessions, rest);
  const calendar = Object.fromEntries(dates.map(d => [d.date, [300, 300, 300]]));
  const plan = () => planTraining('First Team', first, matches, false, calendar, end);
  const changes = plan().flatMap(d => d.change ? [d.change] : []);
  assert.ok(changes.some(c => c.date.startsWith('2027-05')));
  for (const change of changes) calendar[change.date] = change.to;
  assert.ok(plan().every(d => !d.change));
  assert.throws(() => planTraining('Youth', first, [], false, undefined, '2027-09-07'), /366/);
});

test('live calendar protects travel, matches and days outside loaded weeks', () => {
  const days = planTraining('First Team', start, [], false, {
    [start]: [402, 300, 300], '2027-01-02': [402, 500, 402], '2027-01-03': [301, 303, 300],
  });
  assert.deepEqual(days[0].sessions, ['Keep existing schedule']);
  assert.deepEqual(days[1].sessions, ['Match']);
  assert.deepEqual(days[2].current, ['Recovery', 'Conditioning', 'Rest']);
  assert.deepEqual(days[2].change, {date:'2027-01-03', from:[301,303,300], to:[300,300,300]});
  assert.equal(days[0].change, undefined);
  assert.equal(days[1].change, undefined);
  assert.equal(days[3].change, undefined);
  assert.deepEqual(days[2].sessions, rest);
  assert.deepEqual(days[3].sessions, ['Keep existing schedule']);
});

test('development targets and restricted B-team pool', () => {
  for (const [team, physical, individual] of [['Youth', 2, 4], ['Reserve', 3, 3]]) {
    const sessions = planTraining(team, start, []).slice(0, 7).flatMap(d => d.sessions);
    assert.equal(sessions.filter(s => s === 'Conditioning').length, physical);
    assert.equal(sessions.filter(s => s === 'Individual Development').length, individual);
    assert.ok(sessions.includes('Transition – Restrict'));
  }
  const b = planTraining('Reserve', start, [], true).flatMap(d => d.sessions);
  assert.ok(b.includes('Defensive Ball Work'));
  assert.ok(!b.includes('Chance Conversion'));
});

test('fixtures across weeks and outside preview protect recovery and reduce load', () => {
  const dates = ['2026-12-31', '2027-01-07', '2027-01-10', '2027-01-29'];
  for (const squad of ['First Team', 'Reserve', 'Youth']) {
    const plan = planTraining(squad, start, dates);
    assert.equal(plan.length, 28);
    for (const i of [0, 7, 10]) assert.deepEqual(plan[i].sessions, rest);
    assert.deepEqual(plan[6].sessions, ['Match']);
    for (const i of [5, 8]) assert.ok(!plan[i].sessions.includes('Conditioning'));
  }
});

test('replanning moves the match and restores available days', () => {
  const plan = dates => planTraining('First Team', start, dates);
  assert.deepEqual(plan([start])[1].sessions, rest);
  const moved = plan(['2027-01-06']);
  assert.deepEqual(moved[5].sessions, ['Match']);
  assert.ok(moved[4].sessions.includes('Chance Creation'));
  assert.deepEqual(moved, plan(['2027-01-06', '2027-01-06']));
  assert.throws(() => plan(['2027-02-29']), /Invalid date/);
});

test('ZaZ 2.0 Wednesday/Saturday example and preseason switch', () => {
  const first = '2027-03-01';
  const week = planTraining('First Team', first, ['2027-03-03', '2027-03-06']);
  assert.deepEqual(week.slice(0, 7).map(d => d.sessions), [
    ['Conditioning', 'Pressing Trap', 'Line of Engagement'],
    ['Attacking Ball Work', 'Pressing Trap', 'Line of Engagement'],
    ['Match'], rest, ['Chance Creation', 'In Possession Shape', 'In Possession Shape'], ['Match'], rest,
  ]);
  const pre = planTraining('First Team', first, [], false, undefined, '2027-04-01', true);
  assert.deepEqual(pre[2].sessions, ['In Possession Shape', 'Pressing Trap', 'Line of Engagement']);
  assert.deepEqual(pre[30].sessions, rest);
});

test('Troodon stage 2A includes defensive shadow play and five Recovery sessions', () => {
  const week = planTraining('Reserve', '2027-03-01', ['2027-03-06']).slice(0, 7);
  assert.deepEqual(week[3].sessions, ['Defensive Shadow Play', 'Transition – Restrict', 'Recovery']);
  assert.equal(week.flatMap(d => d.sessions).filter(s => s === 'Recovery').length, 5);
  assert.deepEqual(week[4].sessions, ['Conditioning', 'Individual Development', 'Recovery']);
  const youth = planTraining('Youth', '2027-03-01', ['2027-03-06']);
  assert.deepEqual(youth[4].sessions, ['Individual Development', 'Recovery', 'Rest']);
});

import test from 'node:test';
import assert from 'node:assert/strict';
import { fmtPlayingTime, playingTimeScore } from '../src/lib/playing-time.ts';

test('playing time uses signed FM score bands for numeric and string levels', () => {
  for (const [low, high, label] of [
    [-100, -40, 'Alienated'], [-39, -30, 'Unhappy'], [-29, -20, 'Concerned'],
    [-19, 20, 'Satisfied'], [21, 49, 'Happy'], [50, 74, 'Very happy'], [75, 100, 'Delighted'],
  ]) {
    for (let n = low; n <= high; n++) {
      assert.equal(fmtPlayingTime(n), `${label} (${n})`);
      assert.equal(fmtPlayingTime(String(n), String(n)), `${label} (${n})`);
    }
  }
});

test('playing time preserves older descriptions and excludes missing values', () => {
  for (const value of [null, undefined, '', ' ', 'unavailable', -101, -102, 101])
    assert.equal(fmtPlayingTime(value), '–');
  assert.equal(fmtPlayingTime('Content', 'Happy with playing time'), 'Happy with playing time');
});

test('playing-time sort keys are numeric and invalid scores stay missing', () => {
  assert.deepEqual(
    ['9', '-10', '54', '100', '-101', 'unavailable', null].map(playingTimeScore),
    [9, -10, 54, 100, null, null, null],
  );
});

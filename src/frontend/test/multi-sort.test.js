import { test } from 'node:test';
import assert from 'node:assert/strict';
import { nextTick } from 'vue';
import { sortByRules, useMultiSort } from '../src/lib/multi-sort.ts';

test('unsorted and single-row tables skip value extraction and return an independent array', () => {
  const value = () => { throw new Error('unnecessary value extraction'); };
  const rows = [{ id: 2 }, { id: 1 }];
  const sorted = sortByRules(rows, [], value);
  assert.deepEqual(sorted, rows);
  assert.notEqual(sorted, rows);
  assert.deepEqual(sortByRules([rows[0]], [{ key: 'id', dir: 1 }], value), [rows[0]]);
});

test('multi sorting resolves ties in priority order and keeps missing values last', () => {
  const rows = [
    { id: 1, score: 10, age: 20 },
    { id: 2, score: null, age: 18 },
    { id: 3, score: 10, age: 18 },
    { id: 4, score: 20, age: null },
    { id: 5, score: 10, age: 18 },
  ];
  const sorted = sortByRules(rows, [{ key: 'score', dir: -1 }, { key: 'age', dir: 1 }], (row, key) => row[key]);
  assert.deepEqual(sorted.map(row => row.id), [4, 3, 5, 1, 2]);
  assert.deepEqual(rows.map(row => row.id), [1, 2, 3, 4, 5]);
});

test('shift adds and reverses secondary sorting while ordinary clicks reset it', async () => {
  const sorting = useMultiSort(() => ({ key: 'score', dir: -1 }));
  sorting.toggle('age', true, true);
  assert.deepEqual(sorting.rules.value, [{ key: 'score', dir: -1 }, { key: 'age', dir: -1 }]);
  sorting.toggle('age', true, true);
  assert.equal(sorting.rules.value[1].dir, 1);
  sorting.toggle('name', false, false);
  await nextTick();
  assert.deepEqual(sorting.rules.value, [{ key: 'name', dir: 1 }]);
});

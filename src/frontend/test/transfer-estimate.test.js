import { test } from 'node:test';
import assert from 'node:assert/strict';

const { minimumBidEstimate, minimumBidEstimateTitle } = await import('../src/lib/transferEstimate.ts');

test('uses a listed player asking price before market value', () => {
  assert.deepEqual(
    minimumBidEstimate({ listed: true, askingPrice: 2_500_000, value: 1_800_000 }),
    { amount: 2_500_000, basis: 'askingPrice' },
  );
});

test('uses the listed fee field when the raw asking price is unavailable', () => {
  assert.deepEqual(
    minimumBidEstimate({ listed: true, fee: 2_000_000, value: 1_500_000 }),
    { amount: 2_000_000, basis: 'askingPrice' },
  );
});

test('uses market value for an unlisted player instead of a stale fee', () => {
  assert.deepEqual(
    minimumBidEstimate({ listed: false, fee: 2_000_000, value: 1_500_000 }),
    { amount: 1_500_000, basis: 'marketValue' },
  );
});

test('returns no estimate when values are missing, invalid, or non-positive', () => {
  assert.equal(minimumBidEstimate({ listed: true, askingPrice: -1, value: 0 }), null);
  assert.equal(minimumBidEstimate({}), null);
});

test('explains that the estimate is not a guaranteed acceptance threshold', () => {
  assert.match(minimumBidEstimateTitle({ value: 1_000_000 }), /not exposed/);
  assert.match(minimumBidEstimateTitle({}), /No estimate/);
});

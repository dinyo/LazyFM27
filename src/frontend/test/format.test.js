// Formatting tests. The modules are TypeScript with extensionless imports, so
// the same resolve hook and window stub as analysis.test.js are used. The store
// is imported directly because currency and wage period live there.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { registerHooks } from 'node:module';

registerHooks({
  resolve(specifier, context, next) {
    if (specifier.startsWith('.') && !/\.(ts|js|json|node)$/.test(specifier)) {
      try {
        return next(`${specifier}.ts`, context);
      } catch {
        /* fall through to the default resolution */
      }
    }
    return next(specifier, context);
  },
});

globalThis.window = { api: {} };

const { state } = await import('../src/stores/state.ts');
const { fmtMoney, fmtMoneyFull, fmtWage, fmtDate, parseMoney, wageSuffix } = await import('../src/lib/format.ts');

const currency = (cur) => {
  state.cur = cur;
};

test('fmtMoney renders an en dash for null, undefined, NaN and Infinity', () => {
  currency('£');
  assert.equal(fmtMoney(null), '–');
  assert.equal(fmtMoney(undefined), '–');
  assert.equal(fmtMoney(NaN), '–');
  assert.equal(fmtMoney(Infinity), '–');
  assert.equal(fmtMoney(-Infinity), '–');
});

test('fmtMoney keeps zero and small values on the base unit', () => {
  currency('£');
  assert.equal(fmtMoney(0), '£0');
  assert.equal(fmtMoney(999), '£999');
  assert.equal(fmtMoney(-0), '£0');
});

test('fmtMoney scales to K, M and B with the expected precision', () => {
  currency('£');
  assert.equal(fmtMoney(1000), '£1K');
  assert.equal(fmtMoney(1500), '£2K');
  assert.equal(fmtMoney(1_000_000), '£1.0M');
  assert.equal(fmtMoney(1_234_567), '£1.2M');
  assert.equal(fmtMoney(1e9), '£1.00B');
  assert.equal(fmtMoney(2.5e9), '£2.50B');
});

test('fmtMoney keeps the sign for negative amounts', () => {
  currency('£');
  assert.equal(fmtMoney(-1_000_000), '£-1.0M');
  assert.equal(fmtMoney(-999), '£-999');
});

test('fmtMoneyFull keeps the complete club amount without K, M or B suffixes', () => {
  currency('£');
  assert.equal(fmtMoneyFull(52_654_056), '£52,654,056');
  assert.equal(fmtMoneyFull(-27_889_173), '£-27,889,173');
});

test('fmtMoney converts with the selected currency rate', () => {
  currency('€');
  assert.equal(fmtMoney(1_000_000), '€1.2M');
  currency('$');
  const dollars = fmtMoney(2_000_000);
  assert.ok(dollars.startsWith('$'));
  assert.ok(dollars.includes('M'));
  assert.equal(fmtMoney(1_000_000), '$1.4M');
});

test('fmtMoney falls back to pounds for an unknown currency', () => {
  currency('¥');
  assert.equal(fmtMoney(1000), '£1K');
  currency('£');
});

test('fmtWage converts the weekly amount by the selected period', () => {
  currency('£');
  state.wagePer = 'w';
  assert.equal(fmtWage(1000), '£1K');
  state.wagePer = 'm';
  assert.equal(fmtWage(1000), '£4K');
  state.wagePer = 'y';
  assert.equal(fmtWage(1000), '£52K');
  state.wagePer = 'w';
});

test('fmtWage returns an en dash for null and non-finite input', () => {
  currency('£');
  assert.equal(fmtWage(null), '–');
  assert.equal(fmtWage(undefined), '–');
  assert.equal(fmtWage(NaN), '–');
});

test('wageSuffix reflects the selected period', () => {
  state.wagePer = 'w';
  assert.equal(wageSuffix(), '/wk');
  state.wagePer = 'm';
  assert.equal(wageSuffix(), '/mo');
  state.wagePer = 'y';
  assert.equal(wageSuffix(), '/yr');
  state.wagePer = 'w';
});

test('fmtDate turns ISO dates into day-month-year', () => {
  assert.equal(fmtDate('2027-06-15'), '15-06-2027');
  assert.equal(fmtDate('2027-06-15T00:00:00'), '15-06-2027');
  assert.equal(fmtDate('1999-12-01'), '01-12-1999');
});

test('fmtDate leaves short and empty values alone', () => {
  assert.equal(fmtDate(null), '–');
  assert.equal(fmtDate(undefined), '–');
  assert.equal(fmtDate(''), '–');
  assert.equal(fmtDate('2027-06'), '2027-06');
  assert.equal(fmtDate('soon'), 'soon');
});

test('parseMoney reads K, M and B suffixes case-insensitively', () => {
  currency('£');
  assert.equal(parseMoney('2k'), 2000);
  assert.equal(parseMoney('1.5M'), 1_500_000);
  assert.equal(parseMoney('3.5 m'), 3_500_000);
  assert.equal(parseMoney('1.25B'), 1_250_000_000);
  assert.equal(parseMoney('250'), 250);
  assert.equal(parseMoney('0'), 0);
});

test('parseMoney accepts a comma as the decimal separator and ignores spaces', () => {
  currency('£');
  assert.equal(parseMoney('1,5M'), 1_500_000);
  assert.equal(parseMoney(' 2 K '), 2000);
});

test('parseMoney returns null for missing or unparseable input', () => {
  currency('£');
  assert.equal(parseMoney(null), null);
  assert.equal(parseMoney(undefined), null);
  assert.equal(parseMoney(''), null);
  assert.equal(parseMoney('abc'), null);
  assert.equal(parseMoney('.'), null);
  assert.equal(parseMoney('£1M'), null);
});

test('parseMoney inverts the selected currency rate', () => {
  currency('£');
  assert.equal(parseMoney('1.5M'), 1_500_000);
  currency('€');
  const euros = parseMoney('1.16M');
  assert.ok(Math.abs(euros - 1_000_000) < 1);
  currency('$');
  const dollars = parseMoney('1.35M');
  assert.ok(Math.abs(dollars - 1_000_000) < 1);
  currency('£');
});

// Display formatting. FM stores money in GBP and wages per week; conversion
// happens only here, never inside filters or estimates.
import { state } from '../stores/state';

export const CUR_RATE: Record<string, number> = { '£': 1, '€': 1.16, $: 1.35 };
const WAGE_FACTOR: Record<string, number> = { w: 1, m: 52 / 12, y: 52 };

function wageFactor(): number {
  return WAGE_FACTOR[state.wagePer] || 1;
}

export function fmtMoney(n: number | null | undefined): string {
  if (n == null || !Number.isFinite(n)) return '–';
  const sym = CUR_RATE[state.cur] ? state.cur : '£';
  const val = n * CUR_RATE[sym];
  if (val === 0) return sym + '0';
  const abs = Math.abs(val);
  if (abs >= 1e9) return sym + (val / 1e9).toFixed(2) + 'B';
  if (abs >= 1e6) return sym + (val / 1e6).toFixed(1) + 'M';
  if (abs >= 1e3) return sym + Math.round(val / 1e3) + 'K';
  return sym + Math.round(val);
}

const fullMoneyNumber = new Intl.NumberFormat('en-GB', { maximumFractionDigits: 0 });

/** Full money value for views where abbreviated K/M/B values lose useful detail. */
export function fmtMoneyFull(n: number | null | undefined): string {
  if (n == null || !Number.isFinite(n)) return '–';
  const sym = CUR_RATE[state.cur] ? state.cur : '£';
  return sym + fullMoneyNumber.format(Math.round(n * CUR_RATE[sym]));
}

export function fmtWage(n: number | null | undefined): string {
  return n == null ? '–' : fmtMoney(n * wageFactor());
}

export function fmtDate(s: string | null | undefined): string {
  const value = s ? String(s) : '';
  return value.length >= 10
    ? `${value.slice(8, 10)}-${value.slice(5, 7)}-${value.slice(0, 4)}`
    : value || '–';
}

/** Parse a money string in the selected currency back into internal GBP. */
export function parseMoney(s: string | null | undefined): number | null {
  if (!s) return null;
  const value = String(s).trim().toUpperCase().replace(',', '.');
  const m = value.match(/^([\d.]+)\s*(K|M|B)?/);
  if (!m) return null;
  let n = parseFloat(m[1]);
  if (m[2] === 'K') n *= 1e3;
  else if (m[2] === 'M') n *= 1e6;
  else if (m[2] === 'B') n *= 1e9;
  n /= CUR_RATE[state.cur] || 1;
  return Number.isNaN(n) ? null : n;
}

export function wageSuffix(): string {
  return state.wagePer === 'm' ? '/mo' : state.wagePer === 'y' ? '/yr' : '/wk';
}

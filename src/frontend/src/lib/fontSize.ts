export const DEFAULT_FONT_SIZE = 16;
export const MIN_FONT_SIZE = 10;
export const MAX_FONT_SIZE = 32;
const STORAGE_KEY = 'fm27ms_fontsize';

function normalizeFontSize(value: unknown): number {
  const parsed = Number(value);
  if (!Number.isFinite(parsed)) return DEFAULT_FONT_SIZE;
  return Math.max(MIN_FONT_SIZE, Math.min(MAX_FONT_SIZE, Math.round(parsed)));
}

export function loadFontSize(): number {
  let size = DEFAULT_FONT_SIZE;
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved != null && saved.trim() !== '') size = normalizeFontSize(saved);
  } catch { /* storage unavailable */ }
  applyFontSize(size);
  return size;
}

export function saveFontSize(value: unknown): number {
  const size = normalizeFontSize(value);
  try { localStorage.setItem(STORAGE_KEY, String(size)); } catch { /* storage unavailable */ }
  applyFontSize(size);
  return size;
}

function applyFontSize(size: number): void {
  const classes = ['text-xs', 'text-sm', 'text-base', 'text-lg', 'text-xl', 'text-2xl'];
  const selected = size <= 12
    ? 'text-xs'
    : size <= 14
      ? 'text-sm'
      : size <= 16
        ? 'text-base'
        : size <= 18
          ? 'text-lg'
          : size <= 20
            ? 'text-xl'
            : 'text-2xl';
  document.documentElement.classList.remove(...classes);
  document.documentElement.classList.add(selected);
}

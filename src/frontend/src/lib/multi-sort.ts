import { computed, ref, watch } from 'vue';

export type SortRule = { key: string; dir: number };
const collator = new Intl.Collator('en', { numeric: true });

export function sortByRules<T>(rows: T[], rules: SortRule[], value: (row: T, key: string) => unknown): T[] {
  if (!rules.length || rows.length < 2) return rows.slice();
  return rows.map((row, index) => ({ row, index, values: rules.map(rule => value(row, rule.key)) }))
    .sort((a, b) => {
      for (let i = 0; i < rules.length; i++) {
        const av = a.values[i];
        const bv = b.values[i];
        const missingA = av == null || av === '' || (typeof av === 'number' && !Number.isFinite(av));
        const missingB = bv == null || bv === '' || (typeof bv === 'number' && !Number.isFinite(bv));
        if (missingA && missingB) continue;
        if (missingA) return 1;
        if (missingB) return -1;
        const order = typeof av === 'number' && typeof bv === 'number'
          ? av - bv : collator.compare(String(av), String(bv));
        if (order) return order * rules[i].dir;
      }
      return a.index - b.index;
    }).map(entry => entry.row);
}

export function useMultiSort(primary: () => SortRule) {
  const override = ref<SortRule[] | null>(null);
  const rules = computed(() => override.value ?? (primary().key ? [primary()] : []));
  watch(() => [primary().key, primary().dir], () => { override.value = null; });
  function toggle(key: string, shift: boolean, numeric: boolean): void {
    const current = rules.value;
    const existing = current.find(rule => rule.key === key);
    const next = { key, dir: existing ? -existing.dir : numeric ? -1 : 1 };
    override.value = shift
      ? existing ? current.map(rule => rule.key === key ? next : rule) : [...current, next]
      : [next];
  }
  return { rules, override, toggle };
}

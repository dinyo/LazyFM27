<script lang="ts">
/** Column definition shared by every list view. */
export interface Column {
  key: string;
  label: string;
  align?: 'left' | 'right';
  /** Default width in px, used until the user drags a column wider/narrower. */
  width?: number;
  format?: (value: any, row: any) => string;
  sortValue?: (row: any) => unknown;
  localSort?: boolean;
  /** Optional cell tooltip, commonly used to explain an estimate's source. */
  title?: (row: any) => string;
  /** Freeze this column on the left (the name column). */
  sticky?: boolean;
  /** Hidden until the user enables it from the header menu. */
  defHidden?: boolean;
  /** Always shown regardless of the user's column visibility settings. */
  forceVisible?: boolean;
  /** Leading shortlist toggle column (★). No sort, resize, drag or hide. */
  star?: boolean;
}
</script>

<script setup lang="ts">
import { autoPreview, previewOpen } from '../lib/playerPreview';
import { computed, nextTick, onActivated, onBeforeUnmount, onDeactivated, onMounted, ref, watch } from 'vue';
import type { CSSProperties } from 'vue';
import { applyFilters, nameSortValue, saveShortlist, state } from '../stores/state';
import ClubName from './ClubName.vue';
import { bestMetaPosition, fmtMeta, getAge, metaPaScore, metaScore, natsLabel } from '../lib/models';
import { metricColorClass, tableRankVersion, type RankPopulation, type RankedMetric } from '../lib/rankings';
import UiButton from './ui/UiButton.vue';
import UiCheckbox from './ui/UiCheckbox.vue';
import UiIcon from './ui/UiIcon.vue';
import { notify } from './analysis/ToastHost.vue';

interface Props {
  columns: Column[];
  rows: any[];
  selectable?: boolean;
  selectedIds?: Set<number>;
  idKey?: string;
  emptyText?: string;
  storageKey?: string;
  population?: RankPopulation;
  externalOrder?: boolean;
  rowColor?: (row: any) => string;
  /** Server-windowed mode: rows is a sparse array of placeholders + loaded chunks. */
  remote?: boolean;
  total?: number;
  queryKey?: string | number;
}

const props = withDefaults(defineProps<Props>(), {
  selectable: false,
  selectedIds: () => new Set<number>(),
  idKey: 'id',
  emptyText: 'No matching rows.',
  storageKey: 'default',
  population: 'players',
  externalOrder: false,
  remote: false,
  total: 0,
  queryKey: '',
});
const supportsPlayerActions = computed(() =>
  props.population === 'players' && ['players', 'shortlist', 'myplayer'].includes(props.storageKey),
);

const emit = defineEmits<{
  (e: 'row-click', row: any): void;
  (e: 'update:selectedIds', ids: Set<number>): void;
  (e: 'sort-change', key: string, direction: 1 | -1): void;
  (e: 'range', start: number, end: number): void;
}>();
const usesStoreOrder = computed(() => window.api?.host === 'wails' && props.storageKey !== 'clubs');
const externalOrderActive = computed(() => props.externalOrder ||
  (usesStoreOrder.value && !props.columns.find((column) => column.key === sortKey.value)?.localSort));

const STAR_W = 34;
const ROW_H = 30;

/** Real data columns; the star column is rendered separately and never persisted. */
const dataColumns = computed(() => props.columns.filter((c) => !c.star));

// --- persisted column config ------------------------------------------------
const cfgKey = computed(() => `fm27ms_colcfg_${props.storageKey}`);
const widthKey = computed(() => `fm27ms_colw_${props.storageKey}`);

function readJson<T>(key: string): T | null {
  try {
    const raw = localStorage.getItem(key);
    return raw ? (JSON.parse(raw) as T) : null;
  } catch {
    return null;
  }
}

function writeJson(key: string, value: unknown): void {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {
    /* storage may be unavailable or full: never crash the table over it */
  }
}

const savedOrder = ref<string[]>([]);
const hiddenKeys = ref<Set<string>>(new Set());
const stickyKeys = ref<Set<string>>(new Set());
const colWidths = ref<Record<string, number>>({});

/**
 * Merge the persisted order with the incoming columns: drop unknown saved keys,
 * insert new columns after their nearest known predecessor, keep everything else.
 */
function mergeOrder(columns: Column[], saved: string[]): string[] {
  const keys = columns.map((c) => c.key);
  const known = new Set(keys);
  const order = saved.filter((k) => known.has(k));
  for (let i = 0; i < keys.length; i++) {
    const key = keys[i];
    if (order.includes(key)) continue;
    let insertAt = -1;
    for (let j = i - 1; j >= 0; j--) {
      const at = order.indexOf(keys[j]);
      if (at >= 0) {
        insertAt = at + 1;
        break;
      }
    }
    if (insertAt < 0) {
      insertAt = order.length;
      for (let j = i + 1; j < keys.length; j++) {
        const at = order.indexOf(keys[j]);
        if (at >= 0) {
          insertAt = at;
          break;
        }
      }
    }
    order.splice(insertAt, 0, key);
  }
  return order;
}

function loadConfig(): void {
  const saved = readJson<{ order?: unknown; hidden?: unknown; sticky?: unknown; pinVersion?: number }>(cfgKey.value);
  const rawOrder = saved && Array.isArray(saved.order) ? saved.order.filter((k): k is string => typeof k === 'string') : null;
  const keys = new Set(dataColumns.value.map((c) => c.key));
  const hidden = new Set<string>();
  const sticky = new Set<string>(saved && Array.isArray(saved.sticky)
    ? saved.sticky.filter((k): k is string => typeof k === 'string' && keys.has(k))
    : []);

  if (rawOrder) {
    // Migrate the old default sequence without resetting custom column layouts.
    const firstMeta = rawOrder.indexOf('meta_GK');
    const afterMeta = rawOrder.indexOf('meta_pa_ST') + 1;
    if (firstMeta >= 0 && afterMeta > firstMeta &&
        rawOrder.slice(afterMeta, afterMeta + 4).join(',') === 'clubRep,worldRep,height,foot') {
      rawOrder.splice(firstMeta, 0, ...rawOrder.splice(afterMeta, 4));
    }
    savedOrder.value = rawOrder;
    if (saved && Array.isArray(saved.hidden)) {
      for (const key of saved.hidden) {
        if (typeof key === 'string' && keys.has(key)) hidden.add(key);
      }
    }
    // Columns configured for the first time follow their defHidden default.
    for (const col of dataColumns.value) {
      if (!rawOrder.includes(col.key) && col.defHidden) hidden.add(col.key);
    }
  } else {
    savedOrder.value = dataColumns.value.map((c) => c.key);
    for (const col of dataColumns.value) if (col.defHidden) hidden.add(col.key);
  }
  // Older builds accidentally pinned every mandatory column.
  for (const col of dataColumns.value) {
    if (col.sticky || (col.forceVisible && !saved?.pinVersion)) sticky.delete(col.key);
    if (col.sticky || col.forceVisible || sticky.has(col.key)) hidden.delete(col.key);
  }
  hiddenKeys.value = hidden;
  stickyKeys.value = sticky;
}

function loadWidths(): void {
  const saved = readJson<Record<string, unknown>>(widthKey.value);
  const out: Record<string, number> = {};
  if (saved && typeof saved === 'object') {
    for (const [key, value] of Object.entries(saved)) {
      if (typeof value === 'number' && Number.isFinite(value)) out[key] = Math.max(40, Math.round(value));
    }
  }
  colWidths.value = out;
}

function saveConfig(): void {
  const keys = new Set(dataColumns.value.map((c) => c.key));
  writeJson(cfgKey.value, {
    pinVersion: 1,
    order: mergedOrder.value,
    hidden: [...hiddenKeys.value].filter((k) => keys.has(k)),
    sticky: [...stickyKeys.value].filter((k) => keys.has(k)),
  });
}

function saveWidths(): void {
  const keys = new Set(dataColumns.value.map((c) => c.key));
  const clean: Record<string, number> = {};
  for (const [key, value] of Object.entries(colWidths.value)) {
    if (keys.has(key) && typeof value === 'number' && Number.isFinite(value)) clean[key] = value;
  }
  colWidths.value = clean;
  writeJson(widthKey.value, clean);
}

loadConfig();
loadWidths();
watch(() => props.storageKey, () => {
  loadConfig();
  loadWidths();
});

// Columns introduced after the first load keep their defHidden default.
watch(
  () => props.columns.map((c) => c.key).join('|'),
  () => {
    const known = new Set(savedOrder.value);
    const next = new Set(hiddenKeys.value);
    for (const col of dataColumns.value) {
      if (col.sticky || col.forceVisible) next.delete(col.key);
      else if (!known.has(col.key) && col.defHidden) next.add(col.key);
    }
    hiddenKeys.value = next;
    const available = new Set(dataColumns.value.map((c) => c.key));
    stickyKeys.value = new Set([...stickyKeys.value].filter((k) => available.has(k)));
  },
);

const mergedOrder = computed(() => mergeOrder(dataColumns.value, savedOrder.value));

const columnsByKey = computed(() => new Map(dataColumns.value.map((c) => [c.key, c])));

function columnByKey(key: string): Column | undefined {
  return columnsByKey.value.get(key);
}

/** Visible columns in display order. Sticky columns are always pinned to the front. */
const visibleColumns = computed<Column[]>(() => {
  const byKey = new Map(dataColumns.value.map((c) => [c.key, c]));
  const ordered = mergedOrder.value
    .map((key) => byKey.get(key))
    .filter((c): c is Column => Boolean(c))
    .filter((c) => c.sticky || c.forceVisible || !hiddenKeys.value.has(c.key));
  return [
    ...ordered.filter(c => c.sticky),
    ...ordered.filter(c => !c.sticky && isSticky(c)),
    ...ordered.filter(c => !isSticky(c)),
  ];
});

/** The optional leading shortlist star column, rendered separately from the data columns. */
const starColumn = computed(() => props.columns.find((c) => c.star));

function widthOf(col: Column): number {
  const width = colWidths.value[col.key] ?? col.width ?? 120;
  return showBestMeta.value && col.key === 'meta' ? Math.max(width, 64) + 112 : width;
}

const showBestMeta = computed(() => props.population === 'players' && !!state.metaViewPos && !state.hideMeta);

function bestMetaText(row: any): string {
  const best = bestMetaPosition(row);
  if (!best || best.pos === state.metaViewPos) return '';
  return `(${best.pos} ${fmtMeta(best.score)})`;
}

const totalWidth = computed(
  () => visibleColumns.value.reduce((sum, col) => sum + widthOf(col), 0) + (starColumn.value ? STAR_W : 0),
);

const stickyLeft = computed(() => (starColumn.value ? STAR_W : 0));

/** The star column is pinned at the far left; the name column clears it. */
const starLeft = computed(() => 0);

const pinnedColumns = computed(() => visibleColumns.value.filter((c) => isSticky(c)));
const stickyOffsets = computed(() => {
  const out = new Map<string, number>();
  let left = stickyLeft.value;
  for (const col of pinnedColumns.value) {
    out.set(col.key, left);
    left += widthOf(col);
  }
  return out;
});

function isSticky(col: Column): boolean {
  return col.sticky || stickyKeys.value.has(col.key);
}

/** Sticky columns sit above the scrolling cells, ordered next to the name column. */
function stickyStyle(col: Column, z: number): CSSProperties {
  if (!isSticky(col)) return {};
  return { left: `${stickyOffsets.value.get(col.key) ?? stickyLeft.value}px`, zIndex: z };
}

function headerStyle(col: Column): CSSProperties {
  return {
    width: `${widthOf(col)}px`,
    ...stickyStyle(col, 30),
  };
}

const suppressTextSelection = ref(false);

function preventSelectionOnModifiedClick(e: MouseEvent): void {
  suppressTextSelection.value = e.shiftKey || e.ctrlKey || e.metaKey;
  if (suppressTextSelection.value) e.preventDefault();
}

function clearTextSelectionSuppression(): void {
  suppressTextSelection.value = false;
}

function cellStyle(col: Column): CSSProperties {
  return {
    maxWidth: `${widthOf(col)}px`,
    ...stickyStyle(col, 10),
  };
}

const colSpan = computed(() => visibleColumns.value.length + (starColumn.value ? 1 : 0));

function isPlaceholder(row: any): boolean {
  return props.remote && (!row || row.__placeholder === true);
}

function isShortlisted(row: any, index: number): boolean {
  return !isPlaceholder(row) && state.shortlist.has(rowId(row, index));
}

function toggleShortlist(row: any, index: number): void {
  if (isPlaceholder(row)) return;
  const id = rowId(row, index);
  if (state.shortlist.has(id)) state.shortlist.delete(id);
  else state.shortlist.add(id);
  saveShortlist();
}

// --- sorting ---------------------------------------------------------------
const sortKey = ref('');
const sortDir = ref<1 | -1>(1);
const localSecondarySorts = ref<Array<{ key: string; dir: number }>>([]);
const secondarySorts = computed({
  get: () => usesStoreOrder.value ? state.secondarySorts : localSecondarySorts.value,
  set: (value) => {
    if (usesStoreOrder.value) state.secondarySorts = value;
    else localSecondarySorts.value = value;
  },
});
const sortRules = computed(() => sortKey.value
  ? [{ key: sortKey.value, dir: sortDir.value }, ...secondarySorts.value]
  : []);
function sortPriority(key: string): number {
  return sortRules.value.findIndex((rule) => rule.key === key) + 1;
}
function sortDirection(key: string): number {
  return sortRules.value.find((rule) => rule.key === key)?.dir ?? 1;
}
const collator = new Intl.Collator('en', { numeric: true });

watch(
  () => [usesStoreOrder.value, state.sortKey, state.sortDir] as const,
  ([usesStore]) => {
    if (!usesStore) return;
    sortKey.value = state.sortKey;
    sortDir.value = state.sortDir === 1 ? 1 : -1;
  },
  { immediate: true },
);

/**
 * Cheap keys for columns whose value is derived from the row instead of stored
 * under the column key. Avoids running the full cell formatter once per row.
 */
const derivedSort: Record<string, (row: any) => unknown> = {
  age: (row) => getAge(row),
  meta: (row) => metaScore(row),
  metapa: (row) => metaPaScore(row),
  nat: (row) => natsLabel(row),
};

/** One sort key per row, computed once per sort (never inside the comparator). */
function sortValue(row: any, col: Column): unknown {
  if (col.sortValue) {
    try {
      return col.sortValue(row);
    } catch {
      return null;
    }
  }
  if (col.key === 'name') return nameSortValue(row?.name);
  const value = row?.[col.key];
  if (value != null) return value;
  const derived = derivedSort[col.key];
  if (derived) {
    try {
      return derived(row);
    } catch {
      return value;
    }
  }
  if (!col.format) return value;
  try {
    return col.format(value, row);
  } catch {
    return value;
  }
}

// Numeric check is cached per column definition; the rows reference guards
// against a stale result when a different dataset arrives.
const numericColCache = new WeakMap<Column, { rows: any[]; numeric: boolean }>();

function isNumericCol(col: Column): boolean {
  const cached = numericColCache.get(col);
  if (cached && cached.rows === props.rows) return cached.numeric;
  let numeric = false;
  for (const row of props.rows) {
    if (isPlaceholder(row)) continue;
    const value = col.sortValue ? sortValue(row, col) : row?.[col.key];
    if (value == null) continue;
    numeric = typeof value === 'number';
    break;
  }
  numericColCache.set(col, { rows: props.rows, numeric });
  return numeric;
}

function compareValues(a: unknown, b: unknown): number {
  if (a == null && b == null) return 0;
  if (a == null) return 1;
  if (b == null) return -1;
  if (typeof a === 'number' && typeof b === 'number') return a - b;
  const an = typeof a === 'string' ? Number(a) : typeof a === 'number' ? a : NaN;
  const bn = typeof b === 'string' ? Number(b) : typeof b === 'number' ? b : NaN;
  if (Number.isFinite(an) && Number.isFinite(bn)) return an - bn;
  return collator.compare(String(a), String(b));
}

function toggleSort(col: Column, multi = false): void {
  if (multi && sortKey.value && sortKey.value !== col.key) {
    const existing = secondarySorts.value.find((rule) => rule.key === col.key);
    secondarySorts.value = existing
      ? secondarySorts.value.map((rule) => rule.key === col.key ? { ...rule, dir: -rule.dir } : rule)
      : [...secondarySorts.value, { key: col.key, dir: isNumericCol(col) ? -1 : 1 }];
    if (usesStoreOrder.value) applyFilters();
    return;
  }
  if (!multi) secondarySorts.value = [];
  if (sortKey.value === col.key) {
    sortDir.value = sortDir.value === 1 ? -1 : 1;
  } else {
    sortKey.value = col.key;
    sortDir.value = isNumericCol(col) ? -1 : 1;
  }
  if (usesStoreOrder.value && !col.localSort) {
    state.sortKey = sortKey.value;
    state.sortDir = sortDir.value;
    applyFilters();
  } else {
    emit('sort-change', sortKey.value, sortDir.value);
  }
}

function onHeaderClick(e: MouseEvent, col: Column): void {
  if (suppressHeaderClick) return;
  if ((e.target as HTMLElement | null)?.closest('.resize-grip')) return;
  toggleSort(col, e.shiftKey);
}

function onHeaderKey(e: KeyboardEvent, col: Column): void {
  if (e.key === 'Enter' || e.key === ' ') {
    e.preventDefault();
    toggleSort(col, e.shiftKey);
  }
}

function ariaSort(key: string): 'ascending' | 'descending' | 'none' {
  if (!sortPriority(key)) return 'none';
  return sortDirection(key) === 1 ? 'ascending' : 'descending';
}

/**
 * Keep the virtual table virtual. TanStack's row model creates one wrapper per
 * row before the window can slice it, which is needlessly expensive for the
 * 78k-row player dump. The store already provides the default ordering; only
 * build a sorted copy after the user explicitly clicks a column.
 */
const sortedRows = computed(() => {
  const rows = props.rows;
  if (props.remote) return rows;
  if (externalOrderActive.value && !secondarySorts.value.length) return rows;
  const key = sortKey.value;
  if (!key) return rows;
  const col = columnByKey(key);
  if (!col || rows.length < 2) return rows;

  const rules = sortRules.value.flatMap((rule) => {
    const column = columnByKey(rule.key);
    return column ? [{ ...rule, column }] : [];
  });
  const indexed = rows.map((row, index) => ({
    row,
    index,
    values: rules.map((rule) => sortValue(row, rule.column)),
  }));
  indexed.sort((a, b) => {
    for (let i = 0; i < rules.length; i++) {
      const av = a.values[i];
      const bv = b.values[i];
      if (av == null && bv == null) continue;
      if (av == null) return 1;
      if (bv == null) return -1;
      const order = compareValues(av, bv) * rules[i].dir;
      if (order) return order;
    }
    return a.index - b.index;
  });
  return indexed.map((entry) => entry.row);
});

// --- column resizing -------------------------------------------------------
let cleanupResize: (() => void) | null = null;
// A resize drag must not be interpreted as a header click (sort).
let suppressHeaderClick = false;
const isResizing = ref(false);

function startResize(e: MouseEvent, col: Column): void {
  e.preventDefault();
  e.stopPropagation();
  cleanupResize?.();
  suppressHeaderClick = true;
  isResizing.value = true;
  const startX = e.clientX;
  const startW = widthOf(col);

  const move = (ev: MouseEvent) => {
    const width = Math.max(40, Math.round(startW + ev.clientX - startX));
    colWidths.value = { ...colWidths.value, [col.key]: width };
  };
  const up = () => {
    document.removeEventListener('mousemove', move);
    document.removeEventListener('mouseup', up);
    cleanupResize = null;
    isResizing.value = false;
    saveWidths();
    // The click that ends the drag lands after mouseup; clear the guard afterwards.
    window.setTimeout(() => (suppressHeaderClick = false), 0);
  };

  document.addEventListener('mousemove', move);
  document.addEventListener('mouseup', up);
  cleanupResize = () => {
    document.removeEventListener('mousemove', move);
    document.removeEventListener('mouseup', up);
    suppressHeaderClick = false;
    isResizing.value = false;
    cleanupResize = null;
  };
}

// --- column reordering -----------------------------------------------------
const dragKey = ref('');
const dropKey = ref('');

function onDragStart(e: DragEvent, col: Column): void {
  if (col.sticky) {
    e.preventDefault();
    return;
  }
  dragKey.value = col.key;
  if (e.dataTransfer) {
    e.dataTransfer.setData('text/plain', col.key);
    e.dataTransfer.effectAllowed = 'move';
  }
}

function onDragOver(e: DragEvent, col: Column): void {
  const from = columnByKey(dragKey.value);
  if (!from || col.sticky || isSticky(from) !== isSticky(col)) return;
  e.preventDefault();
  if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
  dropKey.value = col.key;
}

function onDragLeave(col: Column): void {
  if (dropKey.value === col.key) dropKey.value = '';
}

function onDragEnd(): void {
  dragKey.value = '';
  dropKey.value = '';
}

function onDrop(e: DragEvent, col: Column): void {
  e.preventDefault();
  const fromKey = dragKey.value;
  onDragEnd();
  if (!fromKey || fromKey === col.key) return;
  const from = dataColumns.value.find((c) => c.key === fromKey);
  if (!from || from.sticky || col.sticky || isSticky(from) !== isSticky(col)) return;

  const order = mergedOrder.value.slice();
  const fi = order.indexOf(fromKey);
  const ti = order.indexOf(col.key);
  if (fi < 0 || ti < 0) return;
  order.splice(fi, 1);
  order.splice(ti, 0, fromKey);
  savedOrder.value = order;
  saveConfig();
}

// --- header column menu ----------------------------------------------------
const menuOpen = ref(false);
const menuPos = ref({ x: 0, y: 0 });
const menuEl = ref<HTMLElement | null>(null);
const rowMenuEl = ref<HTMLElement | null>(null);
const MENU_W = 210;

function openMenu(e: MouseEvent, col?: Column): void {
  columnMenuKey.value = col?.key ?? '';
  rowMenuOpen.value = false;
  const estimatedH = Math.min(380, dataColumns.value.length * 26 + 70);
  menuPos.value = {
    x: Math.max(4, Math.min(e.clientX, window.innerWidth - MENU_W - 8)),
    y: Math.max(4, Math.min(e.clientY, window.innerHeight - estimatedH - 8)),
  };
  menuOpen.value = true;
}

function closeMenu(): void {
  menuOpen.value = false;
}

const columnMenuKey = ref('');
const rowMenuOpen = ref(false);
const rowMenuPos = ref({ x: 0, y: 0 });
const rowMenuRow = ref<any>(null);
const ROW_MENU_W = 190;

function toggleSticky(key: string): void {
  const col = columnByKey(key);
  if (!col || col.sticky) return;
  const next = new Set(stickyKeys.value);
  if (next.has(key)) next.delete(key);
  else next.add(key);
  stickyKeys.value = next;
  closeMenu();
  saveConfig();
}

function onToggleColumn(key: string, checked: boolean): void {
  const col = columnByKey(key);
  if (!col || col.forceVisible || isSticky(col)) return;
  const next = new Set(hiddenKeys.value);
  if (checked) next.delete(col.key);
  else next.add(col.key);
  hiddenKeys.value = next;
  saveConfig();
}

function resetColumns(): void {
  savedOrder.value = dataColumns.value.map((c) => c.key);
  hiddenKeys.value = new Set(dataColumns.value.filter((c) => c.defHidden && !c.sticky && !c.forceVisible).map((c) => c.key));
  stickyKeys.value = new Set();
  saveConfig();
  closeMenu();
}

function openRowMenu(e: MouseEvent, row: any): void {
  if (!supportsPlayerActions.value || isPlaceholder(row)) return;
  e.preventDefault();
  e.stopPropagation();
  menuOpen.value = false;
  rowMenuRow.value = row;
  rowMenuPos.value = {
    x: Math.max(4, Math.min(e.clientX, window.innerWidth - ROW_MENU_W - 8)),
    y: Math.max(4, Math.min(e.clientY, window.innerHeight - 110)),
  };
  rowMenuOpen.value = true;
}

function rowShortlistAction(add: boolean): void {
  const row = rowMenuRow.value;
  rowMenuOpen.value = false;
  if (!row) return;
  const ids = props.selectedIds.size ? props.selectedIds : [rowId(row, 0)];
  const before = state.shortlist.size;
  for (const id of ids) {
    if (add) state.shortlist.add(id);
    else state.shortlist.delete(id);
  }
  const changed = Math.abs(state.shortlist.size - before);
  if (changed) saveShortlist();
  if (!add && (state.mode === 'shortlist' || state.filters.shortlistOnly)) {
    emit('update:selectedIds', new Set());
    if (!state.shortlist.has(state.selected?.id)) state.selected = null;
  }
  notify(`${changed} ${changed === 1 ? 'player' : 'players'} ${add ? 'added to' : 'removed from'} shortlist`, 'success');
}

function closeMenus(): void {
  menuOpen.value = false;
  rowMenuOpen.value = false;
}

function onDocPointer(e: MouseEvent): void {
  if (menuOpen.value && menuEl.value && !menuEl.value.contains(e.target as Node)) closeMenu();
  if (rowMenuOpen.value && rowMenuEl.value && !rowMenuEl.value.contains(e.target as Node)) rowMenuOpen.value = false;
}

function onDocKey(e: KeyboardEvent): void {
  if (e.key === 'Escape') {
    if (menuOpen.value || rowMenuOpen.value) closeMenus();
    else if (active.value && !e.defaultPrevented &&
        !(e.target as HTMLElement)?.closest('input,textarea,select,[contenteditable="true"],[role="dialog"]')) {
      clearRowSelection();
    }
    return;
  }
  if (props.selectable && (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'a' &&
      scroller.value?.contains(document.activeElement) &&
      !(e.target as HTMLElement)?.closest('input,textarea,select,[contenteditable="true"]')) {
    e.preventDefault();
    emit('update:selectedIds', new Set(sortedRows.value
      .map((row, index) => ({ row, index }))
      .filter(({ row }) => !isPlaceholder(row))
      .map(({ row, index }) => rowId(row, index))));
  }
}

// --- scroll windowing (one small slice, no virtualization library) ---------
const OVERSCAN = 8;
const scroller = ref<HTMLElement | null>(null);
const scrollTop = ref(0);
const viewportH = ref(480);

const rowCount = computed(() => props.remote ? Math.max(0, props.total ?? props.rows.length) : sortedRows.value.length);
const start = computed(() => Math.max(0, Math.floor(scrollTop.value / ROW_H) - OVERSCAN));
const end = computed(() =>
  Math.min(rowCount.value, start.value + Math.ceil(viewportH.value / ROW_H) + OVERSCAN * 2),
);
const slice = computed(() => sortedRows.value.slice(start.value, end.value));
const active = ref(true);
onActivated(() => {
  active.value = true;
  if (!props.remote) return;
  // KeepAlive reactivation may happen after a query reset while the tab was
  // hidden. The visible range did not change, so request it explicitly.
  void nextTick(() => {
    if (active.value) emit('range', start.value, end.value);
  });
});
onDeactivated(() => { active.value = false; });
const selectedId = computed(() => active.value ? state.selected?.[props.idKey] : undefined);
const rowDisplay = computed(() => [
  props.rows, visibleColumns.value, colWidths.value, props.population, starColumn.value, props.rowColor,
  state.cur, state.wagePer, state.hist, state.hideCapa, state.hideMeta,
  state.metaViewPos, state.filters.posMinProf, state.interestKind, tableRankVersion(props.population),
]);
const padTop = computed(() => start.value * ROW_H);
const padBottom = computed(() => Math.max(0, rowCount.value - end.value) * ROW_H);

watch(
  [start, end],
  ([nextStart, nextEnd]) => {
    if (props.remote && active.value) emit('range', nextStart, nextEnd);
  },
  { immediate: true },
);

let scrollFrame = 0;
function onScroll(): void {
  if (scrollFrame) return;
  scrollFrame = requestAnimationFrame(() => {
    scrollFrame = 0;
    const top = scroller.value?.scrollTop ?? 0;
    // Retain the window while the viewport stays within its overscan.
    if (Math.abs(top - scrollTop.value) >= ROW_H * (OVERSCAN / 2)) scrollTop.value = top;
  });
}

watch(
  () => [props.rows, props.queryKey],
  () => {
    if (props.remote && props.queryKey !== undefined) return;
    scrollTop.value = 0;
    if (scroller.value) scroller.value.scrollTop = 0;
  },
);
watch(
  () => props.queryKey,
  () => {
    if (!props.remote) return;
    scrollTop.value = 0;
    if (scroller.value) scroller.value.scrollTop = 0;
    void nextTick(() => {
      if (active.value) emit('range', 0, Math.min(rowCount.value, Math.ceil(viewportH.value / ROW_H) + OVERSCAN * 2));
    });
  },
);

let resizeObserver: ResizeObserver | null = null;
onMounted(() => {
  if (scroller.value) {
    viewportH.value = scroller.value.clientHeight || viewportH.value;
    resizeObserver = new ResizeObserver((entries) => {
      const height = entries[0]?.contentRect.height;
      if (height) viewportH.value = height;
    });
    resizeObserver.observe(scroller.value);
  }
  document.addEventListener('mousedown', onDocPointer, true);
  document.addEventListener('keydown', onDocKey);
  document.addEventListener('mouseup', clearTextSelectionSuppression);
  window.addEventListener('blur', clearTextSelectionSuppression);
});
onBeforeUnmount(() => {
  cancelAnimationFrame(scrollFrame);
  resizeObserver?.disconnect();
  resizeObserver = null;
  cleanupResize?.();
  document.removeEventListener('mousedown', onDocPointer, true);
  document.removeEventListener('keydown', onDocKey);
  document.removeEventListener('mouseup', clearTextSelectionSuppression);
  window.removeEventListener('blur', clearTextSelectionSuppression);
});

// --- selection & row click -------------------------------------------------
const anchorIndex = ref<number | null>(null);

function clearRowSelection(): void {
  if (!active.value) return;
  emit('update:selectedIds', new Set());
  state.selected = null;
  anchorIndex.value = null;
  previewOpen.value = false;
}

function onTableBlankClick(event: MouseEvent): void {
  const target = event.target as HTMLElement;
  if (target.closest('thead,tr[data-player-row],button,input,a')) return;
  clearRowSelection();
}

function selectionColor(row: any, index: number): string | undefined {
  if (isPlaceholder(row)) return undefined;
  if (props.selectedIds.has(rowId(row, index)) || selectedId.value === rowId(row, index)) return '#164e7a';
  return props.rowColor?.(row) || undefined;
}

function rowId(row: any, index: number): number {
  if (isPlaceholder(row)) return -(index + 1);
  const value = row?.[props.idKey];
  return typeof value === 'number' ? value : index;
}

function togglePreview(event: KeyboardEvent): void {
  if (!supportsPlayerActions.value || !state.selected || menuOpen.value) return;
  event.preventDefault();
  if (!event.repeat) previewOpen.value = !previewOpen.value;
}

function onRowClick(e: MouseEvent, row: any, index: number): void {
  if (isPlaceholder(row)) return;
  if (supportsPlayerActions.value && !e.ctrlKey && !e.metaKey && !e.shiftKey) {
    if (selectedId.value === rowId(row, index)) previewOpen.value = !previewOpen.value;
    else if (autoPreview.value) previewOpen.value = true;
  }
  if (document.activeElement !== scroller.value) scroller.value?.focus({ preventScroll: true });
  if (!e.ctrlKey && !e.metaKey && !e.shiftKey && selectedId.value === rowId(row, index) &&
      (!props.selectable || (props.selectedIds.size === 1 && props.selectedIds.has(rowId(row, index))))) {
    emit('row-click', row);
    return;
  }
  if (props.selectable) {
    const id = rowId(row, index);
    if (e.shiftKey && anchorIndex.value != null) {
      // Shift extends from the anchor; Ctrl/Cmd also held keeps the previous range.
      const next = new Set(e.ctrlKey || e.metaKey ? props.selectedIds : []);
      const lo = Math.min(anchorIndex.value, index);
      const hi = Math.max(anchorIndex.value, index);
      for (let j = lo; j <= hi; j++) {
        const rangeRow = sortedRows.value[j];
        if (!isPlaceholder(rangeRow)) next.add(rowId(rangeRow, j));
      }
      emit('update:selectedIds', next);
      state.selected = row;
      emit('row-click', row);
      e.preventDefault();
      return;
    }
    if (e.ctrlKey || e.metaKey) {
      const next = new Set(props.selectedIds);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      emit('update:selectedIds', next);
      anchorIndex.value = index;
      state.selected = row;
      emit('row-click', row);
      return;
    }
    emit('update:selectedIds', new Set([id]));
    anchorIndex.value = index;
  }
  state.selected = row;
  emit('row-click', row);
}

// --- cell rendering --------------------------------------------------------
function safeText(value: unknown): string {
  if (value == null || value === '') return '—';
  if (typeof value === 'number') return Number.isFinite(value) ? String(value) : '—';
  if (typeof value === 'string') return value;
  if (typeof value === 'boolean') return value ? 'Yes' : '—';
  if (value instanceof Date) return Number.isNaN(value.getTime()) ? '—' : value.toLocaleDateString();
  if (Array.isArray(value)) {
    const parts = value.map((item) => safeText(item)).filter((part) => part !== '—');
    return parts.length ? parts.join(', ') : '—';
  }
  if (typeof value === 'object') {
    try {
      const json = JSON.stringify(value);
      return json && json !== '{}' ? json : '—';
    } catch {
      return '—';
    }
  }
  return String(value);
}

function cellText(col: Column, row: any): string {
  if (isPlaceholder(row)) return '';
  if (!col.format) return safeText(row?.[col.key]);
  try {
    return safeText(col.format(row?.[col.key], row));
  } catch {
    return '—';
  }
}

async function copyPlayerName(row: any): Promise<void> {
  try {
    await navigator.clipboard.writeText(String(row?.name ?? ''));
    notify('Player name copied', 'success');
  } catch {
    notify('Could not copy player name', 'error');
  }
}

async function goToPlayerScreen(row: any): Promise<void> {
  if (!window.api?.goToPlayerScreen) {
    notify('Open this action in the desktop app with Football Manager running', 'error');
    return;
  }
  try {
    await window.api.goToPlayerScreen(Number(row?.id));
    notify(`Requested FM profile for ${row.name}`, 'success');
  } catch (error) {
    notify(error instanceof Error ? error.message : String(error), 'error');
  }
}

function metricClass(col: Column, row: any): string {
  if (isPlaceholder(row) || (col.key !== 'ca' && col.key !== 'pa' && col.key !== 'meta' && col.key !== 'metapa')) return '';
  return metricColorClass(col.key as RankedMetric, row, props.population);
}

const menuStyle = computed<CSSProperties>(() => ({
  left: `${menuPos.value.x}px`,
  top: `${menuPos.value.y}px`,
  width: `${MENU_W}px`,
}));
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col" :aria-busy="state.filtersLoading">
    <div v-if="state.filtersLoading" role="status" class="flex items-center gap-2 py-1 text-xs text-slate-400">
      <UiIcon name="loader-2" class="animate-spin" /> Updating rows…
    </div>
    <div
      ref="scroller"
      @keydown.space.self="togglePreview"
      tabindex="0"
      class="min-h-0 flex-1 overflow-auto rounded-md border border-slate-700 bg-slate-900"
      @scroll.passive="onScroll"
      @click="onTableBlankClick"
    >
      <table
        class="table-fixed select-text border-collapse text-xs"
        :class="{ 'select-none': suppressTextSelection }"
        :style="{ width: totalWidth + 'px' }"
      >
        <thead class="text-slate-400">
          <tr title="Right-click for columns" @contextmenu.prevent="openMenu">
            <th
              v-if="starColumn"
              class="sticky left-0 top-0 z-30 border-b border-r border-slate-700 bg-slate-800 px-0 py-1.5 text-center"
              :style="{ left: starLeft + 'px', width: STAR_W + 'px', zIndex: 31 }"
              title="Click a star to add/remove from shortlist"
            >
               <UiIcon name="star" size="0.9rem" />
            </th>
            <th
              v-for="col in visibleColumns"
              :key="col.key"
              role="button"
              tabindex="0"
              :aria-sort="ariaSort(col.key)"
              :draggable="!col.sticky && !isResizing"
               class="group sticky top-0 cursor-pointer select-none overflow-hidden whitespace-nowrap border-b border-slate-700 bg-slate-800 px-2 py-1.5 font-medium"
               :class="[
                 isSticky(col) ? 'z-30 border-r' : 'z-20',
                 col.align === 'right' ? 'text-right' : '',
                  sortPriority(col.key) ? 'text-emerald-300' : '',
                dragKey === col.key ? 'opacity-50' : '',
                dropKey === col.key && dragKey !== col.key ? 'bg-white/10' : '',
              ]"
              :style="headerStyle(col)"
              @contextmenu.prevent.stop="openMenu($event, col)"
              @click="onHeaderClick($event, col)"
              @keydown.enter="onHeaderKey($event, col)"
              @keydown.space="onHeaderKey($event, col)"
              @dragstart="onDragStart($event, col)"
              @dragover="onDragOver($event, col)"
              @dragleave="onDragLeave(col)"
              @drop="onDrop($event, col)"
              @dragend="onDragEnd"
            >
              <span class="block truncate">
                 {{ col.label }}
                 <UiIcon
                    v-if="sortPriority(col.key)"
                    :name="sortDirection(col.key) === 1 ? 'chevron-up' : 'chevron-down'"
                   size="0.8em"
                   class="ml-1 inline-block"
                  />
                  <sup v-if="sortRules.length > 1 && sortPriority(col.key)" class="ml-0.5 text-[9px] text-emerald-300">{{ sortPriority(col.key) }}</sup>
              </span>
              <span
                class="resize-grip absolute right-0 top-0 h-full w-1.5 cursor-col-resize hover:bg-emerald-400/40"
                draggable="false"
                title="Drag to resize"
                @mousedown="startResize($event, col)"
                @click.stop
                @dragstart.stop.prevent
              ></span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-if="padTop > 0" :style="{ height: padTop + 'px' }" aria-hidden="true">
            <td :colspan="colSpan"></td>
          </tr>
          <tr
            v-for="(row, i) in slice"
            data-player-row
            :key="rowId(row, start + i)"
            v-memo="[row, start + i, rowDisplay, selectedIds.has(rowId(row, start + i)), selectedId === rowId(row, start + i), isShortlisted(row, start + i), state.interestTrials.get(row?.id), isPlaceholder(row) ? '' : rowColor?.(row)]"
             class="data-player-row group cursor-pointer select-text hover:bg-white/5"
            :class="[
              selectedIds.has(rowId(row, start + i)) ? 'bg-emerald-400/15' : '',
              selectedIds.has(rowId(row, start + i)) || selectedId === rowId(row, start + i) ? 'has-selection-border' : '',
              selectedId === rowId(row, start + i) ? 'is-selected bg-emerald-400/10' : '',
            ]"
            :style="{ height: ROW_H + 'px', backgroundColor: selectionColor(row, start + i), boxShadow: selectedIds.has(rowId(row, start + i)) || selectedId === rowId(row, start + i) ? 'inset 0 1px #38bdf8, inset 0 -1px #38bdf8' : undefined }"
            @mousedown="preventSelectionOnModifiedClick"
            @contextmenu="openRowMenu($event, row)"
            @click="onRowClick($event, row, start + i)"
          >
            <td
              v-if="starColumn"
              class="sticky left-0 cursor-pointer px-0 text-center"
              :class="selectedIds.has(rowId(row, start + i)) || selectedId === rowId(row, start + i) ? 'bg-emerald-950' : 'bg-slate-900 group-hover:bg-slate-800'"
              :style="{ left: starLeft + 'px', zIndex: 11, width: STAR_W + 'px', backgroundColor: selectionColor(row, start + i) }"
              @click.stop="toggleShortlist(row, start + i)"
            >
              <span
                v-if="!isPlaceholder(row)"
                class="text-base"
                :class="isShortlisted(row, start + i) ? 'text-amber-300' : 'text-slate-500 hover:text-amber-300'"
              >
                 <UiIcon
                   :name="isShortlisted(row, start + i) ? 'star-filled' : 'star'"
                   size="0.95rem"
                 />
              </span>
            </td>
            <td
              v-for="col in visibleColumns"
              :key="col.key"
                class="overflow-hidden text-ellipsis whitespace-nowrap px-2"
                :class="[
                  isSticky(col) ? 'sticky border-r border-slate-700' : '',
                  isSticky(col) ? (selectedIds.has(rowId(row, start + i)) || selectedId === rowId(row, start + i) ? 'bg-emerald-950' : 'bg-slate-900 group-hover:bg-slate-800') : '',
                  col.align === 'right' ? 'text-right tabular-nums' : '',
                  metricClass(col, row),
                ]"
              :style="[cellStyle(col), isSticky(col) ? { backgroundColor: selectionColor(row, start + i) } : {}]"
              :title="isPlaceholder(row) ? undefined : col.title?.(row)"
            >
              <ClubName v-if="col.key === 'club' && !isPlaceholder(row)" :player="row" />
              <div v-else-if="col.key === 'name' && supportsPlayerActions && !isPlaceholder(row)" class="flex min-w-0 items-center justify-between gap-1">
                <span class="min-w-0 flex-1 truncate">{{ cellText(col, row) }}</span>
                <span class="flex shrink-0 items-center opacity-0 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
                  <button type="button" class="rounded p-1 text-slate-500 hover:bg-slate-700 hover:text-slate-100" :aria-label="`Copy ${row.name}`" title="Copy player name" @click.stop="copyPlayerName(row)">
                    <UiIcon name="clipboard" />
                  </button>
                  <button type="button" class="rounded p-1 text-slate-500 hover:bg-slate-700 hover:text-emerald-300" :aria-label="`Go to ${row.name} in Football Manager`" title="Go to player profile in FM" @click.stop="goToPlayerScreen(row)">
                    <UiIcon name="external-link" />
                  </button>
                </span>
              </div>
              <span v-else-if="col.key === 'meta' && showBestMeta && !isPlaceholder(row)" class="grid grid-cols-[104px_minmax(0,1fr)] items-baseline gap-2 tabular-nums">
                <span class="truncate text-left text-[11px] text-slate-500" :title="bestMetaText(row)">{{ bestMetaText(row) }}</span>
                <span class="truncate text-right">{{ cellText(col, row) }}</span>
              </span>
              <template v-else>{{ cellText(col, row) }}</template>
            </td>
          </tr>
          <tr v-if="padBottom > 0" :style="{ height: padBottom + 'px' }" aria-hidden="true">
            <td :colspan="colSpan"></td>
          </tr>
        </tbody>
      </table>
      <div v-if="!rowCount" class="p-6 text-center text-slate-400">{{ emptyText }}</div>
    </div>

    <div
      v-if="menuOpen"
      ref="menuEl"
        class="fixed z-50 max-h-[70vh] overflow-y-auto rounded-md border border-slate-700 bg-slate-900 py-1 text-xs shadow-lg shadow-black/40"
      :style="menuStyle"
      @contextmenu.prevent
    >
      <template v-if="columnMenuKey && columnByKey(columnMenuKey) && !columnByKey(columnMenuKey)?.sticky">
        <div class="truncate border-b border-slate-700 px-2 py-1 text-xs font-semibold text-slate-200">{{ columnByKey(columnMenuKey)?.label }}</div>
        <UiButton variant="ghost" class="w-full justify-start text-left" @click="toggleSticky(columnMenuKey)">
          {{ isSticky(columnByKey(columnMenuKey)!) ? 'Unpin from left' : 'Sticky to left' }}
        </UiButton>
        <div class="border-t border-slate-700" />
      </template>
      <div class="px-2 py-1 text-xs uppercase tracking-wide text-slate-400">Columns</div>
      <label
        v-for="col in mergedOrder"
        :key="col"
        class="flex cursor-pointer items-center gap-2 px-2 py-1 hover:bg-white/5"
        :class="{ 'cursor-not-allowed opacity-50': isSticky(columnByKey(col)!) }"
      >
        <UiCheckbox
          :model-value="!hiddenKeys.has(col)"
          :disabled="columnByKey(col)?.forceVisible || isSticky(columnByKey(col)!)"
          :aria-label="`Show ${columnByKey(col)?.label ?? col}`"
          @update:model-value="onToggleColumn(col, Boolean($event))"
        />
        <span class="truncate">{{ columnByKey(col)?.label ?? col }}</span>
      </label>
      <div class="mt-1 border-t border-slate-700 px-1 pt-1">
        <UiButton
          variant="ghost"
          class="w-full justify-start text-left"
          @click="resetColumns"
        >
          Reset columns
        </UiButton>
      </div>
    </div>

    <div
      v-if="rowMenuOpen && rowMenuRow"
      ref="rowMenuEl"
      class="fixed z-50 rounded-md border border-slate-700 bg-slate-900 py-1 text-xs shadow-lg shadow-black/40"
      :style="{ left: rowMenuPos.x + 'px', top: rowMenuPos.y + 'px', width: ROW_MENU_W + 'px' }"
      @contextmenu.prevent
    >
      <div class="truncate border-b border-slate-700 px-2 py-1 font-semibold text-slate-200">
        {{ selectedIds.size ? `${selectedIds.size} selected` : rowMenuRow.name }}
      </div>
      <UiButton variant="ghost" class="w-full justify-start text-left" @click="rowShortlistAction(true)">
        Add to shortlist
      </UiButton>
      <UiButton variant="ghost" class="w-full justify-start text-left" @click="rowShortlistAction(false)">
        Remove from shortlist
      </UiButton>
    </div>
  </div>
</template>

<style scoped>
.data-player-row:hover > td {
  box-shadow: inset 0 0 0 999px rgb(255 255 255 / 8%);
}
.data-player-row.has-selection-border > td {
  box-shadow: inset 0 1px #38bdf8, inset 0 -1px #38bdf8;
}
.data-player-row.has-selection-border:hover > td {
  box-shadow: inset 0 1px #38bdf8, inset 0 -1px #38bdf8, inset 0 0 0 999px rgb(255 255 255 / 8%);
}
</style>

# Shared components

Small, reusable building blocks for the list views. Headless Vase UI is used only
where it genuinely helps; native HTML is preferred everywhere else.

## DataTable.vue

One table for `players`, `staff`, `shortlist` and `myplayer`.

Props:

| prop | type | default | notes |
| --- | --- | --- | --- |
| `columns` | `Column[]` | — | see `Column` below |
| `rows` | `any[]` | — | filtered rows from the store |
| `selectable` | `boolean` | `false` | adds a leading checkbox column |
| `selectedIds` | `Set<number>` | empty | use `v-model:selected-ids` |
| `idKey` | `string` | `'id'` | field used as the row id |
| `emptyText` | `string` | `'No matching rows.'` | fallback empty message |
| `storageKey` | `string` | `'default'` | namespace for saved column order, visibility and widths |

`Column`:

| field | type | notes |
| --- | --- | --- |
| `key` | `string` | row field to read |
| `label` | `string` | header text |
| `align` | `'left' \| 'right'` | defaults to `left`; right-aligned cells get `tabular-nums` |
| `width` | `number` | default width in px (the user's drag overrides it) |
| `format` | `(value, row) => string` | custom cell text |
| `sticky` | `boolean` | freeze on the left (the Name column); never hideable, not draggable |
| `defHidden` | `boolean` | hidden until enabled from the header menu (only for columns never configured before) |

Behaviour:

- Clicking a header toggles sort (numbers sort numerically, strings via
  `Intl.Collator`); an ▲/▼ marker shows the active column and direction.
- Drag the thin grip on a header's right edge to resize that column (min 40px)
  without triggering a sort. Drag a header onto another to reorder it; the sticky
  name column stays pinned in front and drops onto it append to the end.
- Right-click the header row for a column menu: a checkbox per column plus
  "Reset columns". Closes on outside click or Escape.
- Order, visibility and widths persist in `localStorage` per `storageKey`
  (`fm27ms_colcfg_<key>` and `fm27ms_colw_<key>`). Saved config is merged
  defensively: unknown keys are dropped, new columns are inserted after their
  nearest known predecessor, and malformed JSON is ignored.
- Clicking a row assigns `state.selected` and emits `row-click`. With
  `selectable`, Ctrl/Cmd+click toggles a row, Shift+click extends from the last
  clicked row, and a plain click selects just that row.
- Scroll windowing is a ~30-line slice: only `ceil(viewport / 30px) + overscan`
  rows are rendered, with top/bottom spacer rows at a fixed 30px row height. No
  virtualization library.
- Row and header checkboxes use `Checkbox` from `@vase-ui/vue/checkbox`.

## FilterSidebar.vue

Vertical filter panel used on the left of the Players, Staff and Shortlist views.
Self-contained (no props): it reads and writes `state.filters` and calls the
store's `applyFilters()`, debouncing text/number input by 120 ms.

Sections, top to bottom:

- **Search** — one term matched against name or club.
- **Position** — an inline SVG pitch with clickable position nodes (multi-select,
  no modifier needed) plus a "Min. proficiency" input (1–20, default 15). A
  player passes when any chosen position reaches the proficiency threshold, or —
  for dumps without proficiency data — when it is one of the player's positions.
- **Quality & age** — Age / CA / PA / Meta min–max ranges.
- **Physical** — Height min–max and Foot.
- **Financial** — Max. value and max. wage (shorthand like `10M`, via `parseMoney`).
- **Origin** — Nationality substring.
- **Availability** — My club, Shortlist only, Listed only (transfer or loan),
  Free agents only.
- **Clear filters** restores every managed key to its default.

A small accent dot marks a section that differs from its defaults.

## EmptyState.vue

`kind = loading | error | empty`, optional `message`, optional `retry` button
(emits `retry`). Views render it instead of `DataTable` when there are no rows.

## Styling

Tailwind utility classes use the palette declared in `@theme` in `src/style.css`
(`ink`, `panel`, `line`, `accent`, `gold`) and the default slate scale. Those CSS
custom properties remain the single source of truth for the dark theme.

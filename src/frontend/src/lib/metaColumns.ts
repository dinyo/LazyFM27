import type { Column } from '../components/DataTable.vue';
import { META_POSITIONS, fmtMeta, metaPosition, metaScore, metaPaScore } from './models';

export const metaPositionColumn: Column = {
  key: 'meta_pos', label: 'Meta Pos.', width: 90, forceVisible: true,
  format: (_, row) => metaPosition(row) ?? '–',
  sortValue: metaPosition,
};

function positionColumns(projected: boolean): Column[] {
  const score = projected ? metaPaScore : metaScore;
  return META_POSITIONS.map(pos => ({
    key: `${projected ? 'meta_pa' : 'meta'}_${pos}`,
    label: projected ? `PA ${pos}` : pos,
    width: projected ? 87 : 72, align: 'right', forceVisible: true,
    title: () => `${projected ? 'Meta PA' : 'Meta'} ${pos}`,
    sortValue: row => score(row, pos),
    format: (_, row) => fmtMeta(score(row, pos)),
  }));
}

export const allMetaColumns = [...positionColumns(false), ...positionColumns(true)];

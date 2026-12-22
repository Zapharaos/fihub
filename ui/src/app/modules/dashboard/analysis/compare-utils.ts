import {CompareReport, CompareSide} from './analysis-api.service';

export type CompareFormat = 'percent' | 'money' | 'number' | 'count';

export interface CompareRow {
  key: string;
  format: CompareFormat;
  a: number | null;
  b: number | null;
  /** a − b, null when a side is unknown. */
  diff: number | null;
  /** Side with the better value; null when equal, unknown, or when neither direction is better. */
  winner: 'a' | 'b' | null;
  /** The metric needs an explanation (`analysis.compare.hints.<key>`). */
  hint: boolean;
}

export interface CompareGroup {
  key: string;
  rows: CompareRow[];
}

type Metric = {[K in keyof CompareSide]: CompareSide[K] extends number | null ? K : never}[keyof CompareSide];

/** [metric, format, better direction]. Drawdowns are negative: the highest is the smallest loss. */
type RowDef = [Metric, CompareFormat, ('high' | 'low')?];

const RETURNS: RowDef[] = [['twr', 'percent', 'high'], ['xirr', 'percent', 'high'], ['gain', 'money'], ['income', 'money'], ['fees', 'money']];
const RISK: RowDef[] = [['volatility', 'percent', 'low'], ['max_drawdown', 'percent', 'high'], ['sharpe', 'number', 'high']];
const SIZE: RowDef[] = [['market_value', 'money'], ['cost_basis', 'money'], ['weight', 'percent']];
const ASSETS: RowDef[] = [['score', 'count', 'high'], ['beta', 'number'], ['yield_on_cost', 'percent', 'high']];
const ACCOUNTS: RowDef[] = [['cash_ratio', 'percent'], ['position_count', 'count'], ['effective_positions', 'number']];

/** Rows whose meaning is not obvious from their name. */
const HINTS = new Set(['twr', 'xirr', 'gain', 'income', 'fees', 'volatility', 'max_drawdown', 'sharpe', 'market_value', 'cost_basis', 'score', 'beta',
  'yield_on_cost', 'cash_ratio', 'effective_positions']);

function toRow([key, format, better]: RowDef, sideA: CompareSide, sideB: CompareSide): CompareRow {
  const a = sideA[key] ?? null;
  const b = sideB[key] ?? null;
  const diff = a === null || b === null ? null : a - b;
  const winner = !better || !diff ? null : (diff > 0) === (better === 'high') ? 'a' : 'b';
  return {key, format, a, b, diff, winner, hint: HINTS.has(key)};
}

/**
 * Rows of the comparison table; the last group needs two held assets, or two accounts / brokers. With an asset which is
 * not held, only the figures which can be computed or simulated remain, plus the income and the fees (not available).
 */
export function compareGroups({a, b}: CompareReport): CompareGroup[] {
  if (!a.held || !b.held) {
    const simulated = a.held || b.held;
    return [
      {key: 'returns', rows: RETURNS.filter(([key]) => simulated || key !== 'gain').map(d => toRow(d, a, b))},
      {key: 'risk', rows: RISK.map(d => toRow(d, a, b))},
      ...(simulated ? [{key: 'size', rows: [toRow(['market_value', 'money'], a, b)]}] : []),
    ];
  }
  const groups: [string, RowDef[]][] = [['returns', RETURNS], ['risk', RISK], ['size', SIZE]];
  if (a.kind === 'asset' && b.kind === 'asset') {
    groups.push(['details', ASSETS]);
  } else if (a.kind !== 'asset' && b.kind !== 'asset') {
    groups.push(['details', ACCOUNTS]);
  }
  return groups.map(([key, defs]) => ({key, rows: defs.map(d => toRow(d, a, b))}));
}

/** i18n suffix of the correlation reading. */
export function correlationLevel(correlation: number | null): 'unknown' | 'high' | 'medium' | 'low' {
  if (correlation === null) {
    return 'unknown';
  }
  return correlation >= 0.8 ? 'high' : correlation >= 0.4 ? 'medium' : 'low';
}

/** Keeps at most about `max` items, the last one included. */
export function thin<T>(items: T[], max = 400): T[] {
  const step = Math.ceil(items.length / max);
  return step <= 1 ? items : items.filter((_, i) => i % step === 0 || i === items.length - 1);
}

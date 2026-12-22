import {CompareReport, CompareSide} from './analysis-api.service';
import {compareGroups, correlationLevel, thin} from './compare-utils';

const side = (values: Partial<CompareSide>): CompareSide => ({
  kind: 'asset', id: 'x', name: '', symbol: '', held: true, market_value: 0, cost_basis: 0, weight: 0, twr: 0, xirr: null, gain: 0, income: 0, fees: 0,
  volatility: 0, max_drawdown: 0, sharpe: null, score: null, beta: null, yield_on_cost: null, cash_ratio: null, position_count: null,
  effective_positions: null, ...values,
});
const report = (a: Partial<CompareSide>, b: Partial<CompareSide>) => ({a: side(a), b: side(b)}) as CompareReport;

describe('compare-utils', () => {
  const row = (r: CompareReport, key: string) => compareGroups(r).flatMap(g => g.rows).find(x => x.key === key);

  it('should pick the better side in the right direction', () => {
    const r = report({twr: 0.2, volatility: 0.3, max_drawdown: -0.4, gain: 10}, {twr: 0.1, volatility: 0.1, max_drawdown: -0.1, gain: 5});
    expect(row(r, 'twr')).toMatchObject({winner: 'a', diff: 0.1});
    expect(row(r, 'volatility')?.winner).toBe('b');
    expect(row(r, 'max_drawdown')?.winner).toBe('b');
    expect(row(r, 'gain')?.winner).toBeNull();
  });

  it('should not pick a side when equal or unknown', () => {
    const r = report({twr: 0.1, sharpe: 1}, {twr: 0.1, sharpe: null});
    expect(row(r, 'twr')?.winner).toBeNull();
    expect(row(r, 'sharpe')).toMatchObject({winner: null, diff: null});
  });

  it('should only show the details shared by both kinds', () => {
    expect(row(report({}, {}), 'beta')).toBeDefined();
    expect(row(report({kind: 'account'}, {kind: 'broker'}), 'cash_ratio')).toBeDefined();
    expect(compareGroups(report({}, {kind: 'broker'})).map(g => g.key)).toEqual(['returns', 'risk', 'size']);
  });

  it('should keep only what can be computed for an asset not held', () => {
    const keys = (r: CompareReport) => compareGroups(r).flatMap(g => g.rows).map(x => x.key);
    const notHeld = {held: false, income: null, fees: null};
    const mixed = keys(report({}, notHeld));
    expect(mixed).toEqual(expect.arrayContaining(['twr', 'gain', 'income', 'fees', 'market_value']));
    expect(mixed).not.toContain('score');
    expect(mixed).not.toContain('cost_basis');
    const none = keys(report(notHeld, notHeld));
    expect(none).not.toContain('gain');
    expect(none).not.toContain('market_value');
    expect(none).toContain('fees');
  });

  it('should read the correlation', () => {
    expect([null, 0.9, 0.5, 0, -0.9].map(correlationLevel)).toEqual(['unknown', 'high', 'medium', 'low', 'low']);
  });

  it('should thin a long series and keep its ends', () => {
    const items = Array.from({length: 1000}, (_, i) => i);
    const out = thin(items);
    expect(out.length).toBeLessThanOrEqual(401);
    expect([out[0], out[out.length - 1]]).toEqual([0, 999]);
    expect(thin([1, 2])).toEqual([1, 2]);
  });
});

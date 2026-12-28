import {TranslateService} from '@ngx-translate/core';
import {budgetProgress, categoryOptions, chartSeries, compareYears, elapsedMonths, previousAverage} from './spending-utils';

describe('spending utils', () => {
  it('names the default categories until they are renamed, and sorts them', () => {
    const translate = {instant: (key: string) => key.split('.').pop()} as unknown as TranslateService;
    expect(categoryOptions([{id: '1', key: 'travel', name: ''}, {id: '2', key: 'cash', name: 'Withdrawals'}, {id: '3', key: '', name: 'Pets'},
      {id: '4', key: 'taxes', name: '', icon: '🔥'}], translate))
      .toEqual([{id: '3', label: 'Pets', icon: '🏷️'}, {id: '4', label: 'taxes', icon: '🔥'}, {id: '1', label: 'travel', icon: '✈️'},
        {id: '2', label: 'Withdrawals', icon: '💶'}]);
  });

  it('counts the started months of a year', () => {
    expect(elapsedMonths(2026, new Date(2026, 1, 28))).toBe(2);
    expect(elapsedMonths(2025, new Date(2026, 1, 28))).toBe(12);
  });

  it('compares a year with the same months of the previous one', () => {
    const months = (previous: string[], current: string[]) =>
      [previous, current].flatMap(year => Array.from({length: 12}, (_, i) => year[i] ?? '0'));
    const totals = months(['10', '10', '10', '10'], ['0', '30', '50']);
    expect(compareYears(months(['1', '2', '3', '4'], ['0', '10', '20']), totals, 3))
      .toEqual({previous: 6, current: 30, average: 15, change: 24});
    expect(compareYears(months([], ['5']), months([], ['5']), 1)).toEqual({previous: 0, current: 5, average: 5, change: undefined});
  });

  it('gives a color to the biggest categories of a chart and groups the others', () => {
    const categories = [['1', '1'], ['9', '0'], ['0', '3'], ['1', '0'], ['-5', '0']].map((amounts, i) => ({id: 'abcde'[i], amounts}));
    const series = (...hidden: string[]) => chartSeries(categories, hidden, 2)
      .map(x => `${x.color ?? '-'}${x.categories.map(c => c.id).join('')}${x.hidden ? ' hidden' : ''}`);
    expect(series()).toEqual(['0b', '1c', '-ad']);
    // still too many for the free color: the legend does not move
    expect(series('b')).toEqual(['0b hidden', '1c', '-ad']);
    expect(series('b', 'd')).toEqual(['0b hidden', '1c', '0a', '-d hidden']);
    expect(series('a', 'd')).toEqual(['0b', '1c', '-ad hidden']);
    expect(series('a', 'b', 'c', 'd')).toEqual(['0b hidden', '1c hidden', '-ad hidden']);
  });

  it('averages the previous months since the first one with data', () => {
    expect(previousAverage(['0', '10', '0', '99'], ['0', '50', '20', '120'])).toBe(5);
    expect(previousAverage(['0', '99'], ['0', '99'])).toBeUndefined();
    expect(previousAverage(['0', '0'], ['0', '0'])).toBeUndefined();
  });

  it('computes the progress of a budget', () => {
    expect(budgetProgress('100', '79.99')).toEqual({spent: '79.99', left: '20.01', percent: 79, state: 'ok'});
    expect(budgetProgress('100', '80')).toEqual({spent: '80.00', left: '20.00', percent: 80, state: 'close'});
    expect(budgetProgress('0.3', '0.3')).toEqual({spent: '0.30', left: '0.00', percent: 100, state: 'close'});
    expect(budgetProgress('100', '120.5')).toEqual({spent: '120.50', left: '-20.50', percent: 120, state: 'over'});
    expect(budgetProgress('100', '-5')).toEqual({spent: '0.00', left: '100.00', percent: 0, state: 'ok'});
    expect(budgetProgress('100', undefined).percent).toBe(0);
  });
});

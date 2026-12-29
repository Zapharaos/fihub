import {TranslateService} from '@ngx-translate/core';
import {addMonths, budgetProgress, categoryChanges, categoryOptions, chartSeries, elapsedMonths, figures, monthlyAverage, previousAverage, topPayees} from './spending-utils';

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

  it('averages a year since its first month with spending', () => {
    expect(monthlyAverage(['0', '10', '20'], ['0', '30', '50'])).toBe(15);
    expect(monthlyAverage(['0'], ['0'])).toBeUndefined();
  });

  it('compares two periods', () => {
    const now = figures({income: ['100', '100'], totals: ['30', '20'], invested: ['0', '0'],
      categories: [{category_id: 'a', amounts: ['30', '15']}, {category_id: 'b', amounts: ['0', '5']}, {amounts: ['1.1', '2.2']}]})!;
    const before = figures({income: ['0'], totals: ['60'], invested: ['0'], categories: [{category_id: 'a', amounts: ['60']}, {amounts: ['3.3']}]})!;
    expect([now.income, now.spending]).toEqual([200, 50]);
    expect(categoryChanges(now, before)).toEqual([
      {id: 'a', now: 45, before: 60, diff: -15, percent: -25, width: 100},
      {id: 'b', now: 5, before: 0, diff: 5, percent: undefined, width: expect.closeTo(33.3, 1)},
    ]);
    expect(figures({income: ['0'], totals: ['0'], invested: ['0'], categories: []})).toBeUndefined();
    expect(figures(undefined)).toBeUndefined();
  });

  it('adds up the payments of a payee, refunds deducted', () => {
    const payment = (counterparty: string, converted: string, counted = true) => ({counterparty, converted, counted});
    expect(topPayees([payment('Shop', '10'), payment('SHOP ', '5'), payment('Vet', '40'), payment('Vet', '-30'), payment('Employer', '-2000', false),
      payment('Abroad', ''), payment('Refund', '-3')])).toEqual([{name: 'Shop', amount: 15, payments: 2}, {name: 'Vet', amount: 10, payments: 2}]);
  });

  it('moves a month', () => {
    expect([addMonths('2026-01', -1), addMonths('2026-12', 1), addMonths('2026-03', -12)]).toEqual(['2025-12', '2027-01', '2025-03']);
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
    expect(budgetProgress('100', '79.99')).toEqual({amount: '100', left: '20.01', percent: 79, state: 'ok'});
    expect(budgetProgress('100', '80')).toEqual({amount: '100', left: '20.00', percent: 80, state: 'close'});
    expect(budgetProgress('0.3', '0.3')).toEqual({amount: '0.3', left: '0.00', percent: 100, state: 'close'});
    expect(budgetProgress('100', '120.5')).toEqual({amount: '100', left: '20.50', percent: 120, state: 'over'});
    expect(budgetProgress('100', '-5')).toEqual({amount: '100', left: '100.00', percent: 0, state: 'ok'});
    expect(budgetProgress('100', undefined).percent).toBe(0);
  });
});

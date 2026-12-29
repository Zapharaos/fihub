import {TranslateService} from '@ngx-translate/core';
import {addMonths, assignSlots, budgetAdvice, budgetAt, budgetHistory, budgetProgress, budgetSuggestion, categoryChanges, categoryOptions, chartSeries, cumulativeSpending, elapsedMonths, figures, groupedOptions, incomeView, isIncome, monthlyAverage, monthlyCost, parsePeriod, periodBudget,
  previousAverage, topPayees, yearLabel, yearlyAverages} from './spending-utils';

describe('spending utils', () => {
  it('names the default categories until they are renamed, and sorts them', () => {
    const translate = {instant: (key: string) => key.split('.').pop()} as unknown as TranslateService;
    expect(categoryOptions([{id: '1', key: 'travel', name: ''}, {id: '2', key: 'cash', name: 'Withdrawals'}, {id: '3', key: '', name: 'Pets'},
      {id: '4', key: 'taxes', name: '', icon: '🔥'}], translate))
      .toEqual([{id: '3', label: 'Pets', icon: '🏷️'}, {id: '4', label: 'taxes', icon: '🔥'}, {id: '1', label: 'travel', icon: '✈️'},
        {id: '2', label: 'Withdrawals', icon: '💶'}]);
  });

  it('shows the income as it shows the spending', () => {
    const categories = [{id: 's', key: 'salary', income: true}, {id: 'i', key: 'investments'}, {id: 'g', key: 'groceries'}];
    const payments = [{id: '1', amount: '-100', converted: '-90', category_id: 's', counted: false}, {id: '2', amount: '-5', converted: '', counted: false},
      {id: '3', amount: '20', converted: '20', category_id: 'i', counted: false}, {id: '4', amount: '-3', converted: '-3', category_id: 'g', counted: true}];
    expect(payments.filter(p => isIncome(p, categories)).map(p => p.id)).toEqual(['1', '2']);
    expect(incomeView({months: ['2026-01'], totals: ['10'], income: ['100'], categories: [], income_categories: [{category_id: 's', amounts: ['100']}]}))
      .toMatchObject({months: ['2026-01'], totals: ['100'], categories: [{category_id: 's', amounts: ['100']}]});
    const translate = {instant: (key: string) => key.split('.').pop()} as unknown as TranslateService;
    const options = [{id: 'g', label: 'g', icon: ''}, {id: 's', label: 's', icon: '', income: true}];
    expect(groupedOptions(options, translate).map(g => g.label)).toEqual(['spending', 'income']);
    expect(groupedOptions(options, translate, true).map(g => g.label)).toEqual(['income', 'spending']);
  });

  it('tells how each budget was kept', () => {
    const months = ['2026-01', '2026-02', '2026-03', '2026-04'];
    const option = (id: string, ...budgets: [string, string][]) => ({id, label: id, icon: '', budgets: budgets.map(([month, amount]) => ({month, amount}))});
    const [a, b, ...others] = budgetHistory([option('a', ['2020-01', '40'], ['2026-03', '50']),
      option('b', ['2026-02', '100']), option('ended', ['2026-01', '10'], ['2026-04', '']), option('without')], {
      months, totals: ['0', '100', '100', '100'],
      categories: [{category_id: 'a', amounts: ['0', '45', '61', '50']}, {category_id: 'b', amounts: ['0', '12', '33', '0']}],
    });
    expect(others).toEqual([]);
    // the months before the first payment are left out
    expect(a.months.map(m => [m.month, m.budget, m.state])).toEqual([['2026-02', '40', 'over'], ['2026-03', '50', 'over'], ['2026-04', '50', 'kept']]);
    expect(a).toMatchObject({kept: 1, count: 3, average: '52.00', budget: '50', advice: undefined});
    expect(b).toMatchObject({kept: 3, count: 3, advice: {key: 'lower', amount: 35}});
    expect(budgetHistory([option('a', ['2020-01', '40'])], {months, totals: ['0', '0', '0', '0']})).toEqual([]);
  });

  it('adds up the recurring payments per month', () => {
    expect(monthlyCost([{amount: '30', period: '1m', state: 'active'}, {amount: '120', period: '12m', state: 'late'}, {amount: '99', period: '1m', state: 'stopped'},
      {amount: '12', period: '2w', state: 'active'}])).toBeCloseTo(30 + 10 + 26);
  });

  it('suggests a budget from the months since the first payment', () => {
    const spending = {totals: ['0', '10', '10', '10'], categories: [{category_id: 'a', amounts: ['0', '12', '0', '31']}, {category_id: 'refunded', amounts: ['0', '-5', '0', '0']}]};
    expect(budgetSuggestion(spending, 'a')).toEqual({average: 15, highest: 35, count: 3});
    expect(budgetSuggestion(spending, 'refunded')).toBeUndefined();
    expect(budgetSuggestion(spending, 'b')).toBeUndefined();
    expect(budgetSuggestion({...spending, totals: ['0', '0', '10', '10']}, 'a')).toBeUndefined();
  });

  it('advises another budget when the current one does not match the spending', () => {
    const spending = {totals: ['10', '10', '10', '10'], categories: [{category_id: 'a', amounts: ['60', '40', '62', '38']}]};
    const advice = (...amounts: string[]) => budgetAdvice(spending, {id: 'a', label: '', icon: '', budgets: amounts.map((amount, i) => ({month: `2026-0${i + 1}`, amount}))});
    expect(advice('45')).toEqual({key: 'raise', amount: 50});
    expect(advice('100')).toEqual({key: 'lower', amount: 65});
    // only the current budget counts: once followed, the advice is gone
    expect([advice('45', '50'), advice('100', '65'), advice('70'), advice('45', ''), advice()]).toEqual([undefined, undefined, undefined, undefined, undefined]);
  });

  it('reads the period of an address', () => {
    const now = new Date(2026, 1, 10);
    expect(['2026-02', '2025', '2026', 'last-12-months'].map(p => parsePeriod(p, now)))
      .toEqual([{year: 2026, month: 2}, {year: 2025, month: 0}, {year: 2026, month: 0}, {year: 0, month: 0}]);
    expect(['2026-03', '2027', '2026-13', 'x', '', null].map(p => parsePeriod(p, now))).toEqual(Array(6).fill(undefined));
    expect([yearLabel(2025, 12, 'en'), yearLabel(2025, 1, 'en'), yearLabel(2025, 6, 'en')]).toEqual(['2025', 'January 2025', 'January – June 2025']);
  });

  it('counts the started months of a year', () => {
    expect(elapsedMonths(2026, new Date(2026, 1, 28))).toBe(2);
    expect(elapsedMonths(2025, new Date(2026, 1, 28))).toBe(12);
  });

  it('averages a year since its first month with spending', () => {
    const months = ['2025-12', '2026-01', '2026-02'];
    const after = new Date(2026, 2, 3);
    expect(monthlyAverage(months, ['0', '10', '20'], ['0', '30', '50'], after)).toBe(15);
    expect(monthlyAverage(['2026-01'], ['0'], ['0'], after)).toBeUndefined();
    // the month in progress is left out, unless it is alone
    expect(monthlyAverage(months, ['0', '10', '20'], ['0', '30', '50'], new Date(2026, 1, 3))).toBe(10);
    expect(monthlyAverage(months, ['0', '0', '20'], ['0', '0', '50'], new Date(2026, 1, 3))).toBe(20);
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

  it('keeps the budget of each month', () => {
    const budgets = [{month: '2025-03', amount: '100'}, {month: '2025-05', amount: ''}, {month: '2025-07', amount: '150'}];
    expect(['2025-02', '2025-03', '2025-04', '2025-05', '2026-01'].map(m => budgetAt(budgets, m))).toEqual(['', '100', '100', '', '150']);
    expect(budgetAt(undefined, '2025-01')).toBe('');
    // the months without budget count neither for the budget nor for the spending
    expect(periodBudget(budgets, ['2025-02', '2025-03', '2025-04', '2025-05'], ['999', '50', '60', '999'])).toEqual({amount: '200.00', left: '90.00', percent: 55, state: 'ok'});
    expect(periodBudget(budgets, ['2025-02'], ['999'])).toBeUndefined();
  });

  it('adds up the spending of a month day by day', () => {
    const payment = (date: string, converted: string, counted = true) => ({date: `${date}T00:00:00Z`, converted, counted});
    const payments = [payment('2026-02-01', '10'), payment('2026-02-03', '0.1'), payment('2026-02-03', '0.2'), payment('2026-02-04', '-5'),
      payment('2026-02-02', '99', false), payment('2026-01-02', '99'), payment('2026-02-20', '7')];
    expect(cumulativeSpending(payments, '2026-02', 4)).toEqual([10, 10, 10.3, 5.3]);
    expect(cumulativeSpending(payments, '2026-02')).toHaveLength(28);
  });

  it('averages the months of each year, from the first one with spending', () => {
    expect(yearlyAverages(['2025-10', '2025-11', '2025-12', '2026-01'], ['0', '10', '30', '8'], ['0', '10', '40', '9']))
      .toEqual([{year: '2025', average: 20}, {year: '2026', average: 8}]);
    const started = [['2025-12', '2026-01', '2026-02'], ['30', '10', '1'], ['30', '10', '1']] as const;
    expect(yearlyAverages([...started[0]], [...started[1]], [...started[2]], new Date(2026, 1, 3))).toEqual([{year: '2025', average: 30}, {year: '2026', average: 10}]);
  });

  it('keeps the color of a line when others come and go', () => {
    // an unpicked line stays in the legend, until a new one needs its color
    expect(assignSlots(['a', 'b', 'c'], ['a', 'c', ''])).toEqual(['a', 'b', 'c', '']);
    expect(assignSlots(['a', 'b', 'c', 'd', 'e', 'f', 'g'], ['a', 'c', 'h'])).toEqual(['a', 'h', 'c', 'd', 'e', 'f', 'g']);
  });
});

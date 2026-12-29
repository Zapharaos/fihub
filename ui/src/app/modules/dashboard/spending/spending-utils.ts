import {TranslateService} from '@ngx-translate/core';
import {ModelsRecurringPayment, ModelsSpending, ModelsSpendingBudget, ModelsSpendingCategory, ModelsSpendingPayment, ModelsTransaction} from '@core/api';
import {SERIES_COLORS} from '@shared/utils/portfolio-charts';

/** Colors of the categories in the charts, checked for color blindness in this order. */
export const SERIES = [...SERIES_COLORS.slice(0, 5), '#84cc16', '#d946ef'];

export interface CategoryOption {
  id: string;
  label: string;
  icon: string;
  /** Category of the money in. */
  income?: boolean;
  /** Budget of the current month (absent: none). */
  budget?: string;
  /** History of the budget, oldest first. */
  budgets?: ModelsSpendingBudget[];
}

/** Icons of the default categories, until the user picks another one. */
const DEFAULT_ICONS: Record<string, string> = {
  housing: '🏠', utilities: '💡', groceries: '🛒', dining: '🍽️', transport: '🚆', travel: '✈️', shopping: '🛍️', leisure: '🎬',
  health: '🩺', education: '🎓', insurance: '🛡️', taxes: '🏛️', cash: '💶', fees: '🧾', investments: '📈',
  salary: '💼', benefits: '👪', rental: '🔑', interest: '🐷', sales: '📦',
};
/** Icon of a category created without one. */
export const CUSTOM_ICON = '🏷️';

/** Icons offered for a category. */
export const CATEGORY_ICONS = [...new Set([
  CUSTOM_ICON, ...Object.values(DEFAULT_ICONS),
  '☕', '🍺', '🍕', '🥐', '🚗', '⛽', '🚲', '🚌', '🅿️', '🏨', '🏖️', '👕', '💄', '💇', '💊', '🦷', '🏋️', '⚽', '🎮', '🎵', '📚', '📺', '📱',
  '💻', '🌐', '🔧', '🛋️', '🧹', '🌱', '👶', '🧸', '🐾', '🎁', '❤️', '👪', '💍', '💼', '🏦', '💳', '🐷', '🔥', '💧', '📦', '⭐',
])];

/** Filter of the transactions on the payments without category. */
export const UNCATEGORIZED = 'none';

/** Whether a listed transaction is spending without category: money in needs none, and other accounts have none. */
export function needsCategory(t: ModelsTransaction): boolean {
  return t.account?.type === 'bank' && !t.spending_category_id && (t.transaction_type === 'WITHDRAWAL' || t.transaction_type === 'FEE');
}

/** Categories with their displayed name (the one of the user, else the translation of the default one), sorted by it. */
export function categoryOptions(categories: ModelsSpendingCategory[], translate: TranslateService): CategoryOption[] {
  return categories
    .map(c => ({id: c.id ?? '', label: c.name || translate.instant(`spending.category.${c.key}`) as string,
      icon: c.icon || DEFAULT_ICONS[c.key ?? ''] || CUSTOM_ICON, income: c.income || undefined, budget: c.budget || undefined, budgets: c.budgets}))
    .sort((a, b) => a.label.localeCompare(b.label));
}

/** Categories in two groups, the spending first (`incomeFirst`: last). */
export function groupedOptions(options: CategoryOption[], translate: TranslateService, incomeFirst = false) {
  const groups = [false, true].map(income => ({label: translate.instant(income ? 'spending.tile.income' : 'spending.tile.spending') as string, items: options.filter(o => !!o.income === income)}));
  return (incomeFirst ? groups.reverse() : groups).filter(g => g.items.length);
}

/** Whether a payment is part of the income: neither the spending nor the investments. */
export function isIncome(p: ModelsSpendingPayment, categories: ModelsSpendingCategory[]): boolean {
  return !p.counted && categories.find(c => c.id === p.category_id)?.key !== 'investments';
}

/** The income in place of the spending: every chart and table then works the same for both. */
export function incomeView(s: ModelsSpending): ModelsSpending {
  return {...s, categories: s.income_categories, totals: s.income};
}

/** Number of months of a year that have started. */
export function elapsedMonths(year: number, now = new Date()): number {
  return year === now.getFullYear() ? now.getMonth() + 1 : 12;
}

const sumNumbers = (amounts: number[]) => amounts.reduce((total, a) => total + a, 0);
const sum = (amounts: string[]) => amounts.reduce((total, a) => total + Number(a), 0);

/** The months without the one in progress, which would lower an average, unless it is alone. */
function fullMonths<T>(months: string[], values: T[], now: Date): T[] {
  const current = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`;
  return values.length > 1 && months.at(-1) === current ? values.slice(0, -1) : values;
}

/** Average per full month, from the first month with any spending. undefined without spending. */
export function monthlyAverage(months: string[], amounts: string[], totals: string[], now = new Date()): number | undefined {
  const first = totals.findIndex(t => Number(t) !== 0);
  const counted = first < 0 ? [] : fullMonths(months, amounts.slice(first), now);
  return counted.length ? sum(counted) / counted.length : undefined;
}

export interface Figures {
  income: number;
  spending: number;
  invested: number;
  /** Spending by category ('': without category). */
  categories: Map<string, number>;
}

/** Figures of a period, `value` giving the one of a list of months (default: their sum). undefined without any data. */
export function figures(s: ModelsSpending | undefined, value: (amounts: string[]) => number | undefined = sum): Figures | undefined {
  const of = (amounts?: string[]) => value(amounts ?? []) ?? 0;
  const result = {income: of(s?.income), spending: of(s?.totals), invested: of(s?.invested),
    categories: new Map((s?.categories ?? []).map(c => [c.category_id ?? '', of(c.amounts)]))};
  return result.income || result.spending || result.invested ? result : undefined;
}

/** Difference of an amount with the one of another period. No percentage when it was not spending (nothing, a refund). */
export function difference(now: number, before: number) {
  const diff = Math.round((now - before) * 100) / 100;
  return {now, before, diff, percent: before > 0 ? Math.round(diff * 100 / before) : undefined};
}

/** "+12.00" and "+14 %": the sign of the amount tells more from less. */
export function changeOf(now: number, before: number) {
  const {diff, percent} = difference(now, before);
  return {amount: diff.toFixed(2), sign: diff > 0 ? '+' : '', percent: percent === undefined ? '' : `${percent > 0 ? '+' : ''}${percent} %`};
}

/** Value of the "last 12 months", in an address and as a year. */
export const ROLLING_PERIOD = 'last-12-months';
export const ROLLING = 0;

/** Period of an address: a month (YYYY-MM), a year (month: 0) or the last 12 months. undefined when it is none, or did not start. */
export function parsePeriod(text: string | null, now = new Date()): {year: number; month: number} | undefined {
  if (text === ROLLING_PERIOD) {
    return {year: ROLLING, month: 0};
  }
  const [, year, month] = /^(\d{4})(?:-(0[1-9]|1[0-2]))?$/.exec(text ?? '')?.map(Number) ?? [];
  const started = year < now.getFullYear() || year === now.getFullYear() && (month || 0) <= now.getMonth() + 1;
  return year && started ? {year, month: month || 0} : undefined;
}

/** "2025", or "January – June 2025" when only its first months count. */
export function yearLabel(year: number | string, months: number, locale: string): string {
  const first = monthLabel(`${year}-01`, locale, {month: 'long'});
  return months === 12 ? `${year}` : months === 1 ? `${first} ${year}`
    : `${first} – ${monthLabel(`${year}-${String(months).padStart(2, '0')}`, locale, {month: 'long', year: 'numeric'})}`;
}

/** Categories which changed, the biggest change first; `width` is the share of the biggest one, in percent. */
export function categoryChanges(now: Figures, before: Figures) {
  const rows = [...new Set([...now.categories.keys(), ...before.categories.keys()])]
    .map(id => ({id, ...difference(now.categories.get(id) ?? 0, before.categories.get(id) ?? 0)}))
    .filter(r => r.diff !== 0)
    .sort((a, b) => Math.abs(b.diff) - Math.abs(a.diff));
  return rows.map(r => ({...r, width: Math.abs(r.diff) * 100 / Math.abs(rows[0].diff)}));
}

/** Payees with the most spending, their payments added up. Payments without exchange rate are left out. */
export function topPayees(payments: ModelsSpendingPayment[], count = 5) {
  const payees = new Map<string, {name: string; amount: number; payments: number}>();
  for (const p of payments) {
    const name = (p.counterparty || p.description || '').trim();
    if (!p.counted || !name || !p.converted) {
      continue;
    }
    const payee = payees.get(name.toLowerCase()) ?? {name, amount: 0, payments: 0};
    payees.set(name.toLowerCase(), {...payee, amount: payee.amount + Number(p.converted), payments: payee.payments + 1});
  }
  return [...payees.values()].filter(p => p.amount > 0).sort((a, b) => b.amount - a.amount).slice(0, count);
}

/** Name of a month (YYYY-MM). */
export function monthLabel(month: string, locale: string, format: Intl.DateTimeFormatOptions): string {
  return new Intl.DateTimeFormat(locale, {...format, timeZone: 'UTC'}).format(new Date(`${month}-01T00:00:00Z`));
}

/** The month (YYYY-MM) `count` months later (earlier when negative). */
export function addMonths(month: string, count: number): string {
  const [year, m] = month.split('-').map(Number);
  return new Date(Date.UTC(year, m - 1 + count, 1)).toISOString().slice(0, 7);
}

/**
 * Entries of a chart and its legend, the biggest category first. The `count` biggest have a color each (an index), kept
 * whatever is hidden; the others share one entry without color, unless few enough are visible to take the colors left
 * free. Every category is in one entry, hidden or not.
 */
export function chartSeries<T extends {id: string; amounts: string[]}>(categories: T[], hidden: string[], count = 7) {
  const isHidden = (c: T) => hidden.includes(c.id);
  const ranked = categories.filter(c => sum(c.amounts) > 0).sort((a, b) => sum(b.amounts) - sum(a.amounts));
  const main = ranked.slice(0, count).map((c, i) => ({color: i as number | undefined, categories: [c], hidden: isHidden(c)}));
  const free = main.filter(x => x.hidden).map(x => x.color);
  const rest = ranked.slice(count);
  const visible = rest.filter(c => !isHidden(c));
  const named = visible.length <= free.length ? visible : [];
  const others = rest.filter(c => !named.includes(c));
  return [
    ...main,
    ...named.map((c, i) => ({color: free[i], categories: [c], hidden: false})),
    ...(others.length ? [{color: undefined, categories: others, hidden: others.every(isHidden)}] : []),
  ];
}

/**
 * Average of the months before the last one, from the first month with any spending: the months before the bank
 * account was linked do not lower it. undefined without such a month.
 */
export function previousAverage(amounts: string[], totals: string[]): number | undefined {
  const first = totals.findIndex(t => Number(t) !== 0);
  const previous = first < 0 ? [] : amounts.slice(first, -1);
  return previous.length ? previous.reduce((sum, a) => sum + Number(a), 0) / previous.length : undefined;
}

/** Budget of a month (YYYY-MM): the last one set until then. '' without any. */
export function budgetAt(budgets: ModelsSpendingBudget[] | undefined, month: string): string {
  return (budgets ?? []).filter(b => (b.month ?? '') <= month).at(-1)?.amount ?? '';
}

/** Budget of a period and what was spent of it: only the months with a budget count. undefined without any. */
export function periodBudget(budgets: ModelsSpendingBudget[] | undefined, months: string[], amounts: string[]) {
  const budgeted = months.map((month, i) => ({budget: Number(budgetAt(budgets, month)), spent: Number(amounts[i] ?? 0)})).filter(m => m.budget > 0);
  return budgeted.length
    ? budgetProgress(budgeted.reduce((total, m) => total + m.budget, 0).toFixed(2), budgeted.reduce((total, m) => total + m.spent, 0).toFixed(2)) : undefined;
}

/** A budget is a round amount: the next multiple of 5. */
const roundUp = (amount: number) => Math.ceil(amount / 5) * 5;

/** What was spent on a category each month, from the first one with any spending. */
function monthlyAmounts(s: ModelsSpending | undefined, id: string): number[] {
  const first = (s?.totals ?? []).findIndex(t => Number(t) !== 0);
  return first < 0 ? [] : (s?.categories?.find(c => c.category_id === id)?.amounts ?? []).slice(first).map(Number);
}

/** Better amount for the current budget of a category, when it does not match its spending: exceeded half of the time, or always largely kept. */
export function budgetAdvice(s: ModelsSpending | undefined, {id, budgets}: CategoryOption) {
  const budget = Number(budgets?.at(-1)?.amount);
  const suggested = budgetSuggestion(s, id);
  if (!budget || !suggested) {
    return undefined;
  }
  const over = monthlyAmounts(s, id).filter(amount => amount > budget).length;
  return over * 2 >= suggested.count && suggested.average > budget ? {key: 'raise', amount: suggested.average}
    : suggested.highest <= budget * 0.8 ? {key: 'lower', amount: suggested.highest} : undefined;
}

/** Budgets to suggest for a category, from what was spent on it: the average and the highest month. undefined before 3 months of payments. */
export function budgetSuggestion(s: ModelsSpending | undefined, id: string) {
  const amounts = monthlyAmounts(s, id);
  const average = roundUp(sumNumbers(amounts) / amounts.length);
  return amounts.length >= 3 && average > 0 ? {average, highest: roundUp(Math.max(...amounts)), count: amounts.length} : undefined;
}

/** What the recurring payments cost per month, without those which seem stopped. */
export function monthlyCost(recurring: ModelsRecurringPayment[]): number {
  return recurring.filter(r => r.state !== 'stopped').reduce((total, r) => {
    const count = parseInt(r.period ?? '1m', 10);
    return total + Number(r.amount) * (r.period?.endsWith('w') ? 52 / 12 / count : 1 / count);
  }, 0);
}

/** How the budget of each category was kept over the months, from the first one with any spending. Only the categories with a budget in the last month. */
export function budgetHistory(options: CategoryOption[], s: ModelsSpending | undefined) {
  const first = (s?.totals ?? []).findIndex(t => Number(t) !== 0);
  const months = first < 0 ? [] : (s?.months ?? []).slice(first);
  return options.flatMap(option => {
    const {id, budgets} = option;
    const amounts = (s?.categories?.find(c => c.category_id === id)?.amounts ?? []).slice(first);
    const history = months.map((month, i) => {
      const [budget, spent] = [budgetAt(budgets, month) || '0', amounts[i] ?? '0'];
      return {month, budget, spent, left: Math.abs(Number(budget) - Number(spent)).toFixed(2), state: !Number(budget) ? 'none' : Number(spent) > Number(budget) ? 'over' : 'kept'};
    });
    const budget = history.at(-1)?.budget ?? '0';
    if (!Number(budget)) {
      return [];
    }
    const budgeted = history.filter(m => m.state !== 'none');
    const spent = budgeted.map(m => Number(m.spent));
    const count = budgeted.length;
    const kept = budgeted.filter(m => m.state === 'kept').length;
    const average = sumNumbers(spent) / count;
    return [{id, months: history, budget, kept, count, average: average.toFixed(2), advice: budgetAdvice(s, option)}];
  });
}

/** Spending added up day by day over a month (YYYY-MM), one value per day until `days`. */
export function cumulativeSpending(payments: ModelsSpendingPayment[], month: string, days = daysOf(month)): number[] {
  const perDay = Array.from({length: days}, () => 0);
  for (const p of payments) {
    const day = Number(p.date?.slice(8, 10));
    if (p.counted && p.date?.startsWith(month) && day <= days) {
      perDay[day - 1] += Number(p.converted || 0);
    }
  }
  let total = 0;
  return perDay.map(amount => Math.round((total += amount) * 100) / 100);
}

/** Number of days of a month (YYYY-MM). */
export function daysOf(month: string): number {
  const [year, m] = month.split('-').map(Number);
  return new Date(Date.UTC(year, m, 0)).getUTCDate();
}

/** Average per month of each year, from the first month with any spending: a year in progress compares with the others. */
export function yearlyAverages(months: string[], amounts: string[], totals: string[], now = new Date()) {
  const first = Math.max(0, totals.findIndex(t => Number(t) !== 0));
  const years = new Map<string, number[]>();
  months.forEach((month, i) => {
    if (i >= first) {
      years.set(month.slice(0, 4), [...years.get(month.slice(0, 4)) ?? [], Number(amounts[i])]);
    }
  });
  return [...years].map(([year, values]) => {
    const counted = months.at(-1)?.startsWith(year) ? fullMonths(months, values, now) : values;
    return {year, average: sumNumbers(counted) / counted.length};
  });
}

/** Slots (at most `SERIES.length`) after a change of the picked ids. An id keeps its slot once unpicked, until a new one needs it. */
export function assignSlots(slots: string[], ids: string[]): string[] {
  const result = [...slots];
  for (const id of ids.filter(i => !slots.includes(i))) {
    const free = result.length < SERIES.length ? result.length : result.findIndex(s => !ids.includes(s));
    if (free >= 0) {
      result[free] = id;
    }
  }
  return result;
}

/** Progress of a budget: `percent` is rounded down (80: close, over 100 or not), `left` is what exceeds it once over. */
export function budgetProgress(budget: string, spent: string | undefined) {
  const used = Math.max(0, Number(spent ?? 0)); // refunds may exceed the payments
  const cents = Math.round(Number(budget) * 100) - Math.round(used * 100);
  // same rounding as the alerts of the backend
  const percent = Math.floor(Math.round(used * 100) * 100 / Math.round(Number(budget) * 100));
  return {amount: budget, left: (Math.abs(cents) / 100).toFixed(2), percent, state: cents < 0 ? 'over' : percent >= 80 ? 'close' : 'ok'};
}

/** Whether an icon is an image of the user (data URL), not an emoji. */
export function isImage(icon: string): boolean {
  return icon.startsWith('data:');
}

/** Reads an image file as a small icon (data URL): only the reduced copy is sent. Rejects when it is not an image. */
export async function fileToIcon(file: File, size = 96): Promise<string> {
  const url = URL.createObjectURL(file);
  try {
    const image = new Image();
    image.src = url;
    await image.decode();
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = size;
    // an SVG may have no size of its own
    const [w, h] = [image.naturalWidth || size, image.naturalHeight || size];
    const scale = size / Math.max(w, h);
    const context = canvas.getContext('2d')!;
    context.imageSmoothingQuality = 'high';
    context.drawImage(image, (size - w * scale) / 2, (size - h * scale) / 2, w * scale, h * scale);
    return canvas.toDataURL('image/webp', 0.85); // PNG where the browser cannot write WebP
  } finally {
    URL.revokeObjectURL(url);
  }
}

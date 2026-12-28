import {TranslateService} from '@ngx-translate/core';
import {ModelsSpendingCategory, ModelsTransaction} from '@core/api';

export interface CategoryOption {
  id: string;
  label: string;
  icon: string;
  /** Monthly budget (absent: none). */
  budget?: string;
}

/** Icons of the default categories, until the user picks another one. */
const DEFAULT_ICONS: Record<string, string> = {
  housing: '🏠', utilities: '💡', groceries: '🛒', dining: '🍽️', transport: '🚆', travel: '✈️', shopping: '🛍️', leisure: '🎬',
  health: '🩺', education: '🎓', insurance: '🛡️', taxes: '🏛️', cash: '💶', fees: '🧾', investments: '📈',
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
      icon: c.icon || DEFAULT_ICONS[c.key ?? ''] || CUSTOM_ICON, budget: c.budget || undefined}))
    .sort((a, b) => a.label.localeCompare(b.label));
}

/** Number of months of a year that have started. */
export function elapsedMonths(year: number, now = new Date()): number {
  return year === now.getFullYear() ? now.getMonth() + 1 : 12;
}

const sum = (amounts: string[]) => amounts.reduce((total, a) => total + Number(a), 0);
const hasSpending = (amounts: string[]) => amounts.some(a => Number(a) !== 0);

/**
 * Compares a year with the same months of the one before. The amounts cover both years (24 months), only the `elapsed`
 * first months count. No change without any spending the year before; the average starts at the first month with spending.
 */
export function compareYears(amounts: string[], totals: string[], elapsed: number) {
  const current = sum(amounts.slice(12, 12 + elapsed));
  const previous = sum(amounts.slice(0, elapsed));
  const first = totals.slice(12, 12 + elapsed).findIndex(t => Number(t) !== 0);
  return {
    current, previous,
    average: first < 0 ? undefined : current / (elapsed - first),
    change: hasSpending(totals.slice(0, elapsed)) ? current - previous : undefined,
  };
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

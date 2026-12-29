import {NgTemplateOutlet} from '@angular/common';
import {HttpResponse} from '@angular/common/http';
import {Component, computed, DestroyRef, DOCUMENT, inject, OnInit, signal} from '@angular/core';
import {takeUntilDestroyed, toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {ActivatedRoute, Router, RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, finalize, forkJoin, of, Subject, switchMap} from 'rxjs';
import {MenuItem} from 'primeng/api';
import {Button} from 'primeng/button';
import {Menu} from 'primeng/menu';
import {Message} from 'primeng/message';
import {MultiSelect} from 'primeng/multiselect';
import {Select} from 'primeng/select';
import {TableModule} from 'primeng/table';
import {Tab, TabList, TabPanel, TabPanels, Tabs} from 'primeng/tabs';
import {ExportService, ModelsSpending, ModelsSpendingCategory, ModelsSpendingPayment, SpendingService} from '@core/api';
import {exportFilename, ExportFormat} from '@modules/dashboard/transactions/utils/transaction-export';
import {BarChartComponent} from '@shared/components/charts/bar-chart.component';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {EntityAvatarComponent} from '@shared/components/entity-avatar/entity-avatar.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {BrokerImageService, BrokerWithImage} from '@shared/services/broker-image.service';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors} from '@shared/utils/errors';
import {SERIES_COLORS} from '@shared/utils/portfolio-charts';
import {CategoryIconComponent} from '../components/category-icon.component';
import {PaymentCategoryComponent} from '../components/payment-category.component';
import {UncategorizedLinkComponent} from '../components/uncategorized-link.component';
import {addMonths, budgetProgress, categoryChanges, categoryOptions, chartSeries, difference, elapsedMonths, Figures, figures, monthlyAverage, previousAverage, topPayees} from '../spending-utils';

/** Value of the "automatic" choice of a payment, and key of the payments without category. */
const NONE = '';
/** Value of the "all months" choice. */
const ALL = 0;
/** What a period is compared with, besides a month (YYYY-MM) or a year (YYYY): both ones move with the period. */
const AVERAGE = 'average';
const PREVIOUS = 'previous';
const LAST_YEAR = 'last-year';

const TABS = ['overview', 'comparison', 'payments'];
/** Color of the small categories grouped in the chart. */
/** Checked for color blindness in this order. */
const COLORS = [...SERIES_COLORS.slice(0, 5), '#84cc16', '#d946ef'];
const OTHERS_COLOR = 'var(--p-surface-400, #a1a1aa)';

const pad = (month: number) => String(month).padStart(2, '0');
const sumOf = (amounts: string[]) => amounts.reduce((total, a) => total + Number(a), 0);

/** Recap of a month or a year: income, spending per category, comparison with another period, and payments. Each month can be marked as checked. */
@Component({
  selector: 'app-spending',
  imports: [NgTemplateOutlet, FormsModule, RouterLink, TranslatePipe, Button, Menu, Message, MultiSelect, Select, TableModule, Tab, TabList, TabPanel, TabPanels, Tabs, BarChartComponent, ListSkeletonComponent, EntityAvatarComponent, CategoryIconComponent, PaymentCategoryComponent, UncategorizedLinkComponent, MoneyPipe, UtcDatePipe],
  templateUrl: './spending.component.html',
})
export class SpendingComponent implements OnInit {
  private readonly spendingService = inject(SpendingService);
  private readonly brokerImageService = inject(BrokerImageService);
  private readonly exportService = inject(ExportService);
  private readonly notificationService = inject(NotificationService);
  private readonly document = inject(DOCUMENT);
  private readonly translate = inject(TranslateService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly langChange = toSignal(this.translate.onLangChange);
  private readonly reload = new Subject<void>();

  private readonly currentYear = new Date().getFullYear();
  protected readonly year = signal(this.currentYear);
  /** Month of the year (1 to 12, ALL: the whole year). */
  protected readonly month = signal(new Date().getMonth() + 1);
  protected readonly wholeYear = computed(() => this.month() === ALL);
  protected readonly years = computed(() => {
    const first = Math.min(this.spending()?.first_year || this.currentYear, this.currentYear);
    return Array.from({length: this.currentYear - first + 1}, (_, i) => this.currentYear - i);
  });
  protected readonly months = computed(() => {
    this.langChange();
    return [{value: ALL, label: this.translate.instant('spending.all-months') as string},
      ...Array.from({length: elapsedMonths(this.year())}, (_, i) => {
        const month = `${this.year()}-${pad(i + 1)}`;
        return {value: i + 1, label: this.monthLabel(month, {month: 'long'}) + (this.checks().get(month)?.changed === false ? ' ✓' : '')};
      })];
  });
  /** Displayed period, as the API reads it. A year in progress ends with the current month. */
  private readonly period = computed(() => {
    const months = this.wholeYear() ? elapsedMonths(this.year()) : 1;
    return {month: `${this.year()}-${pad(this.month() || months)}`, months};
  });
  /** What the period is compared with. */
  protected readonly compare = signal(AVERAGE);
  protected readonly compareOptions = computed(() => {
    this.langChange();
    const {month} = this.period();
    if (this.wholeYear()) {
      return this.years().filter(y => y !== this.year()).map(y => ({value: y === this.year() - 1 ? PREVIOUS : `${y}`, label: this.comparedLabel(`${y}`)}));
    }
    const [previous, lastYear] = [addMonths(month, -1), addMonths(month, -12)];
    const label = (key: string, m: string) => `${this.translate.instant(key)} (${this.comparedLabel(m)})`;
    const first = `${this.years().at(-1)}-01`;
    const others: {value: string; label: string}[] = [];
    for (let m = `${this.currentYear}-${pad(elapsedMonths(this.currentYear))}`; m >= first; m = addMonths(m, -1)) {
      if (![month, previous, lastYear].includes(m)) {
        others.push({value: m, label: this.comparedLabel(m)});
      }
    }
    return [{value: AVERAGE, label: this.translate.instant('spending.average') as string},
      ...(previous >= first ? [{value: PREVIOUS, label: label('spending.previous-month', previous)}] : []),
      ...(lastYear >= first ? [{value: LAST_YEAR, label: label('spending.last-year', lastYear)}] : []), ...others];
  });
  /** Period to load for the comparison: none for the average, nor without another year. */
  private readonly comparedPeriod = computed(() => {
    const {month, months} = this.period();
    const compare = this.compare();
    if (compare === AVERAGE || !this.compareOptions().some(o => o.value === compare)) {
      return undefined;
    }
    if (this.wholeYear()) {
      // the same months, for a year in progress
      return {month: `${compare === PREVIOUS ? this.year() - 1 : compare}-${pad(months)}`, months};
    }
    return {month: compare === PREVIOUS ? addMonths(month, -1) : compare === LAST_YEAR ? addMonths(month, -12) : compare, months};
  });

  /** Tab of the URL, found again when coming back from a transaction. */
  protected readonly tab = signal(TABS.find(t => t === this.route.snapshot.queryParamMap.get('tab')) ?? TABS[0]);

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly spending = signal<ModelsSpending | undefined>(undefined);
  private readonly compared = signal<ModelsSpending | undefined>(undefined);
  protected readonly checking = signal(false);
  protected readonly exporting = signal(false);
  protected readonly payments = signal<ModelsSpendingPayment[]>([]);
  /** Broker of each account, for its logo. */
  protected readonly brokers = signal(new Map<string | undefined, BrokerWithImage>());
  private readonly categories = signal<ModelsSpendingCategory[]>([]);
  /** Category whose payments are listed (undefined: all, NONE: without category). */
  protected readonly selected = signal<string | undefined>(undefined);

  protected readonly options = computed(() => {
    this.langChange();
    return categoryOptions(this.categories(), this.translate);
  });
  private readonly optionsById = computed(() => new Map(this.options().map(o => [o.id, o])));
  /** Index of the picked month in the spending, which starts with the year before. */
  private readonly monthIndex = computed(() => 11 + this.month());
  /** Months of the period in the spending. */
  private readonly range = computed<[number, number]>(() => this.wholeYear() ? [12, 12 + elapsedMonths(this.year())] : [this.monthIndex(), this.monthIndex() + 1]);
  private readonly current = computed(() => figures(this.spending(), amounts => sumOf(amounts.slice(...this.range()))));
  protected readonly reference = computed(() => {
    if (this.compared()) {
      return figures(this.compared());
    }
    const [i, totals] = [this.monthIndex(), this.spending()?.totals ?? []];
    return this.wholeYear() ? undefined
      : figures(this.spending(), amounts => previousAverage(amounts.slice(i - 12, i + 1), totals.slice(i - 12, i + 1)));
  });
  /** Income, spending, savings and investments of the period, with their change. */
  protected readonly tiles = computed(() => {
    const [now, before] = [this.current(), this.reference()];
    const saved = (f: Figures) => f.income - f.spending;
    const tile = (key: string, value: (f: Figures) => number, hint = '') =>
      ({key, amount: (now ? value(now) : 0).toFixed(2), hint, change: before && this.change(now ? value(now) : 0, value(before))});
    const rate = now && now.income > 0 ? `${Math.round(saved(now) * 100 / now.income)} %` : '';
    return [tile('income', f => f.income), tile('spending', f => f.spending), tile('saved', saved, rate), tile('invested', f => f.invested)];
  });
  protected readonly comparison = computed(() => {
    const before = this.reference();
    if (!before) {
      return undefined;
    }
    const now = this.current() ?? {income: 0, spending: 0, invested: 0, categories: new Map<string, number>()};
    const {diff} = difference(now.spending, before.spending);
    return {
      total: {key: diff > 0 ? 'more' : diff < 0 ? 'less' : 'same', amount: Math.abs(diff).toFixed(2)},
      rows: categoryChanges(now, before).map(r => ({...r, change: this.change(r.now, r.before), now: r.now.toFixed(2), before: r.before.toFixed(2)})),
    };
  });
  /** The other period in a sentence: "your usual average", "November 2026". */
  protected readonly comparedName = computed(() => {
    this.langChange();
    const period = this.comparedPeriod();
    return period ? this.comparedLabel(this.wholeYear() ? period.month.slice(0, 4) : period.month) : this.translate.instant('spending.usual-average') as string;
  });
  private readonly checks = computed(() => new Map((this.spending()?.checks ?? []).map(c => [c.month, c])));
  /** State of the month, or the number of checked months of the year. */
  protected readonly check = computed(() => {
    if (!this.wholeYear()) {
      const check = this.checks().get(this.period().month);
      return {state: !check ? 'none' : check.changed ? 'changed' : 'done', at: check?.checked_at};
    }
    const states = this.monthRows().map(r => r.check);
    const count = states.filter(c => c === 'done').length;
    return {state: count === states.length ? 'done' : states.includes('changed') ? 'changed' : 'none', count, total: states.length};
  });
  /** One row per month of the year. */
  protected readonly monthRows = computed(() => {
    this.langChange();
    const s = this.spending();
    return Array.from({length: elapsedMonths(this.year())}, (_, i) => {
      const at = (amounts?: string[]) => amounts?.[12 + i] ?? '0';
      const month = `${this.year()}-${pad(i + 1)}`;
      const check = this.checks().get(month);
      return {month: i + 1, label: this.monthLabel(month, {month: 'long'}), income: at(s?.income), spending: at(s?.totals),
        saved: (Number(at(s?.income)) - Number(at(s?.totals))).toFixed(2), invested: at(s?.invested),
        check: !check ? 'none' : check.changed ? 'changed' : 'done'};
    });
  });
  protected readonly uncategorized = computed(() => this.payments().filter(p => p.counted && !p.category_id).length);
  protected readonly payees = computed(() => topPayees(this.payments()).map(p => ({...p, amount: p.amount.toFixed(2)})));
  protected readonly biggest = computed(() => this.payments().filter(p => p.counted && Number(p.converted) > 0)
    .sort((a, b) => Number(b.converted) - Number(a.converted)).slice(0, 5));
  /** A month is checked from the header, a year from its table. */
  protected readonly canCheck = computed(() => !this.wholeYear() && !this.loading() && !!this.spending()?.account_count);
  protected readonly moreItems = computed<MenuItem[]>(() => {
    this.langChange();
    const formats: [ExportFormat, string][] = [['xlsx', 'Excel'], ['csv', 'CSV'], ['json', 'JSON']];
    const t = (key: string) => this.translate.instant(`spending.${key}`) as string;
    return [
      ...formats.map(([format, name]) => ({label: `${t('export')} (${name})`, icon: 'pi pi-download', command: () => this.export(format)})),
      {separator: true},
      {label: t('manage'), icon: 'pi pi-tags', routerLink: '/dashboard/spending/categories'},
      ...(this.canCheck() && this.check().state !== 'none' ? [{label: t('check.undo'), icon: 'pi pi-undo', command: () => this.setChecked(false)}] : []),
    ];
  });
  /** Monthly budgets by category: none for a whole year, nor for the investments, never counted as spending. */
  private readonly budgets = computed(() => new Map(this.wholeYear() ? [] : this.categories().filter(c => c.budget && c.key !== 'investments').map(c => [c.id!, c.budget!])));
  protected readonly hasBudget = computed(() => this.budgets().size > 0);
  /** One row per category with something to show, then the total (without id). */
  protected readonly rows = computed(() => {
    const s = this.spending();
    const totals = s?.totals ?? [];
    const total = this.current()?.spending ?? 0;
    const row = (id: string | undefined, amounts: string[]) => {
      const period = amounts.slice(...this.range());
      const amount = sumOf(period);
      return {id, amount: amount.toFixed(2), share: total > 0 && amount >= 0 ? Math.round(amount * 100 / total) : undefined,
        average: monthlyAverage(period, totals.slice(...this.range()))?.toFixed(2)};
    };
    const budgets = this.budgets();
    const spent = s?.categories ?? [];
    // a budget is listed even when nothing was ever spent on it
    const unspent = [...budgets.keys()].filter(id => !spent.some(c => c.category_id === id)).map(id => ({category_id: id, amounts: totals.map(() => '0')}));
    const categories = [...spent, ...unspent].map(c => {
      const r = row(c.category_id ?? NONE, c.amounts ?? []);
      const budget = budgets.get(r.id ?? NONE);
      return {...r, budget: budget ? budgetProgress(budget, r.amount) : undefined};
    }).filter(r => r.budget || Number(r.amount) !== 0)
      .sort((a, b) => Number(b.amount) - Number(a.amount));
    return categories.length ? [...categories, {...row(undefined, totals), budget: undefined}] : [];
  });
  /** Categories hidden from the chart, by its list or its legend. The table and the payments keep them all. */
  private readonly hidden = signal<string[]>([]);
  /** Spending of the year, up to now. */
  private readonly chartRange = computed(() => [12, 12 + elapsedMonths(this.year())]);
  private readonly series = computed(() => {
    this.langChange();
    const categories = (this.spending()?.categories ?? []).map(c => ({id: c.category_id ?? NONE, amounts: (c.amounts ?? []).slice(...this.chartRange())}));
    const hidden = this.hidden();
    return chartSeries(categories, hidden).map(x => {
      const visible = x.categories.filter(c => !hidden.includes(c.id));
      return {
        ...x, visible, color: x.color === undefined ? OTHERS_COLOR : COLORS[x.color],
        label: x.categories.length === 1 ? this.label(x.categories[0].id)
          : this.translate.instant('spending.others', {count: (x.hidden ? x.categories : visible).length}) as string,
      };
    });
  });
  /** Choices of the list of the chart, and those which are visible. */
  protected readonly chartOptions = computed(() => this.series().flatMap(x => x.categories).map(({id}) => ({id, label: this.label(id), icon: this.icon(id)})));
  protected readonly charted = computed(() => this.chartOptions().map(o => o.id).filter(id => !this.hidden().includes(id)));
  /** Bars of the year: the visible categories, or the selected one alone. */
  protected readonly chart = computed(() => {
    const selected = this.selected();
    const series = selected === undefined ? this.series() : this.series().flatMap(x => {
      const visible = x.categories.filter(c => c.id === selected);
      return visible.length ? [{...x, visible, label: this.label(selected)}] : [];
    });
    return {
      rows: (this.spending()?.months ?? []).slice(...this.chartRange())
        .map((label, m) => ({label, parts: series.map(x => x.visible.reduce((sum, c) => sum + Number(c.amounts[m]), 0))})),
      legends: series.map(x => x.label),
      // names of the categories grouped as "others"
      titles: series.map(x => selected === undefined && x.categories.length > 1 ? (x.hidden ? x.categories : x.visible).map(c => this.label(c.id)).join(', ') : ''),
      colors: series.map(x => x.color),
      hidden: selected === undefined ? series.map(x => x.hidden) : undefined,
    };
  });
  protected readonly shownPayments = computed(() => {
    const id = this.selected();
    return id === undefined ? this.payments() : this.payments().filter(p => p.counted && (p.category_id ?? NONE) === id);
  });

  ngOnInit(): void {
    this.reload.pipe(
      switchMap(() => forkJoin({
        // the chart shows the year, and the average needs the one before
        spending: this.spendingService.getSpending(`${this.year()}-12`, 24),
        payments: this.spendingService.listSpendingPayments(this.period().month, this.period().months),
        compared: this.comparedPeriod() ? this.spendingService.getSpending(this.comparedPeriod()!.month, this.comparedPeriod()!.months) : of(undefined),
        categories: this.spendingService.listSpendingCategories(),
      }).pipe(catchError(() => of(undefined)))),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(r => {
      this.failed.set(!r);
      this.loading.set(false);
      if (r) {
        this.spending.set(r.spending);
        this.compared.set(r.compared);
        this.payments.set(r.payments);
        this.categories.set(r.categories);
      }
    });
    this.load();
    // the page does not wait for the logos, nor fail without them
    this.brokerImageService.getAccountsWithImages(true).pipe(catchError(() => of([])), takeUntilDestroyed(this.destroyRef))
      .subscribe(accounts => this.brokers.set(new Map(accounts.map(a => [a.id, a.broker]))));
  }

  protected load(): void {
    this.loading.set(true);
    this.reload.next();
  }

  protected onYearChange(year: number): void {
    this.year.set(year);
    if (this.month() > elapsedMonths(year)) {
      this.month.set(ALL);
    }
    this.onPeriodChange();
  }

  protected onMonthChange(month: number): void {
    this.month.set(month);
    this.onPeriodChange();
  }

  private onPeriodChange(): void {
    this.selected.set(undefined);
    // a month or a year picked by hand does not follow
    if (this.wholeYear()) {
      this.compare.set(PREVIOUS);
    } else if (!this.compareOptions().some(o => o.value === this.compare()) || /\d/.test(this.compare())) {
      this.compare.set(AVERAGE);
    }
    this.load();
  }

  protected onCompareChange(value: string): void {
    this.compare.set(value);
    this.reload.next();
  }

  /** Marks the month, or every month of the year, as checked or not. */
  protected setChecked(checked: boolean): void {
    this.checking.set(true);
    this.spendingService.setSpendingChecks({...this.period(), checked}).pipe(finalize(() => this.checking.set(false))).subscribe({
      next: () => this.reload.next(),
      error: e => handleErrors(e, this.notificationService),
    });
  }

  private export(format: ExportFormat): void {
    this.exporting.set(true);
    // a whole year is named after it: its months to come are left out by the API
    const [month, months] = this.wholeYear() ? [`${this.year()}-12`, 12] : [this.period().month, 1];
    this.exportService.exportSpending(format, month, months, this.lang(), 'response').pipe(finalize(() => this.exporting.set(false))).subscribe({
      next: (response: HttpResponse<Blob>) => {
        const url = URL.createObjectURL(response.body!);
        const link = this.document.createElement('a');
        link.href = url;
        link.download = exportFilename(response.headers.get('Content-Disposition'), format, undefined, 'spending');
        link.click();
        URL.revokeObjectURL(url);
      },
      error: e => handleErrors(e, this.notificationService),
    });
  }

  protected onTab(tab: string | number | undefined): void {
    this.tab.set(`${tab}`);
    void this.router.navigate([], {relativeTo: this.route, queryParams: {tab: tab === TABS[0] ? null : tab}, queryParamsHandling: 'merge', replaceUrl: true});
  }

  /** Picks a category and lists its payments, or shows them all again. */
  protected toggle(id: string): void {
    this.selected.update(current => current === id ? undefined : id);
    if (this.selected() !== undefined) {
      this.onTab('payments');
    }
  }

  /** From the list of the chart. The categories absent from this year stay as they were. */
  protected setCharted(ids: string[] | null): void {
    const options = this.chartOptions().map(o => o.id);
    this.hidden.update(hidden => [...hidden.filter(id => !options.includes(id)), ...options.filter(id => !ids?.includes(id))]);
  }

  /** From the legend: hides an entry, or shows all of it again. */
  protected toggleSeries(index: number): void {
    const {hidden, categories} = this.series()[index];
    const ids = categories.map(c => c.id);
    this.hidden.update(current => [...current.filter(id => !ids.includes(id)), ...(hidden ? [] : ids)]);
  }

  protected setCategory(payment: ModelsSpendingPayment, categoryId: string): void {
    this.spendingService.setPaymentCategory(payment.id ?? '', {category_id: categoryId}).subscribe({
      // refreshed in place, also after a failure: the select goes back to the stored category
      next: () => this.reload.next(),
      error: e => {
        handleErrors(e, this.notificationService);
        this.reload.next();
      },
    });
  }

  protected label(id: string): string {
    return this.optionsById().get(id)?.label ?? this.translate.instant('spending.uncategorized');
  }

  protected icon(id: string): string {
    return this.optionsById().get(id)?.icon ?? '❔';
  }

  /** Title of the displayed period: "December 2026" or "2026". */
  protected periodLabel(): string {
    return this.wholeYear() ? `${this.year()}` : this.monthLabel(this.period().month, {month: 'long', year: 'numeric'});
  }

  protected lang(): string {
    return this.translate.getCurrentLang() ?? 'en';
  }

  /** "November 2026", "2025", or "January – June 2025" next to a year in progress. */
  private comparedLabel(period: string): string {
    const elapsed = elapsedMonths(this.year());
    if (period.length > 4) {
      return this.monthLabel(period, {month: 'long', year: 'numeric'});
    }
    const first = this.monthLabel(`${period}-01`, {month: 'long'});
    return elapsed === 12 ? period : elapsed === 1 ? `${first} ${period}` : `${first} – ${this.monthLabel(`${period}-${pad(elapsed)}`, {month: 'long', year: 'numeric'})}`;
  }

  /** "+12.00" and "+14 %": the sign of the amount tells more from less. */
  private change(now: number, before: number) {
    const {diff, percent} = difference(now, before);
    return {amount: diff.toFixed(2), sign: diff > 0 ? '+' : '', percent: percent === undefined ? '' : `${percent > 0 ? '+' : ''}${percent} %`};
  }

  private monthLabel(month: string, format: Intl.DateTimeFormatOptions): string {
    return new Intl.DateTimeFormat(this.lang(), {...format, timeZone: 'UTC'}).format(new Date(`${month}-01T00:00:00Z`));
  }
}

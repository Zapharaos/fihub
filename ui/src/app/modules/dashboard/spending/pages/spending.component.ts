import {NgTemplateOutlet} from '@angular/common';
import {afterRenderEffect, Component, computed, DestroyRef, inject, OnInit, signal, viewChild} from '@angular/core';
import {takeUntilDestroyed, toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {ActivatedRoute, Router, RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, finalize, forkJoin, of, Subject, switchMap} from 'rxjs';
import {Button} from 'primeng/button';
import {DatePicker} from 'primeng/datepicker';
import {Message} from 'primeng/message';
import {MultiSelect} from 'primeng/multiselect';
import {Select} from 'primeng/select';
import {SelectButton} from 'primeng/selectbutton';
import {TableModule} from 'primeng/table';
import {Tab, TabList, TabPanel, TabPanels, Tabs} from 'primeng/tabs';
import {Tooltip} from 'primeng/tooltip';
import {ModelsSpending, ModelsSpendingAnalysis, ModelsSpendingCategory, ModelsSpendingPayment, SpendingService} from '@core/api';
import {AllocationDonutComponent} from '@modules/dashboard/pages/overview/allocation-donut.component';
import {PAGE_SIZES, preferredPageSize, savePageSize} from '@modules/dashboard/transactions/utils/transaction-filters';
import {BarChartComponent} from '@shared/components/charts/bar-chart.component';
import {LineChartComponent} from '@shared/components/charts/line-chart.component';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {EntityAvatarComponent} from '@shared/components/entity-avatar/entity-avatar.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {BrokerImageService, BrokerWithImage} from '@shared/services/broker-image.service';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors} from '@shared/utils/errors';
import {CategoryIconComponent} from '../components/category-icon.component';
import {PaymentCategoryComponent} from '../components/payment-category.component';
import {SpendingExportDialogComponent} from '../components/spending-export-dialog.component';
import {SpendingForecastComponent} from '../components/spending-forecast.component';
import {SpendingTilesComponent} from '../components/spending-tiles.component';
import {UncategorizedLinkComponent} from '../components/uncategorized-link.component';
import {addMonths, categoryChanges, changeOf, categoryOptions, chartSeries, cumulativeSpending, daysOf, difference, elapsedMonths, Figures, figures, incomeView, isIncome, monthLabel, monthlyAverage,
  parsePeriod, periodBudget, previousAverage, ROLLING, ROLLING_PERIOD, SERIES, topPayees, yearLabel} from '../spending-utils';

/** Value of the "automatic" choice of a payment, and key of the payments without category. */
const NONE = '';
/** Key of the income without category. */
const OTHER_INCOME = 'other-income';
const KINDS = ['income', 'spending'] as const;
type Kind = typeof KINDS[number];
/** Month of a whole year. */
const ALL = 0;
/** What a period is compared with, besides a month (YYYY-MM) or a year (YYYY): both ones move with the period. */
const AVERAGE = 'average';
const PREVIOUS = 'previous';
const LAST_YEAR = 'last-year';
/** Choice of a month or a year by hand. */
const OTHER = 'other';

const TABS = ['overview', 'payments', 'comparison'];
/** Color of the small categories grouped in the chart. */
const OTHERS_COLOR = 'var(--p-surface-400, #a1a1aa)';

const NO_FIGURES: Figures = {income: 0, spending: 0, invested: 0, categories: new Map()};

const pad = (month: number) => String(month).padStart(2, '0');
const sumOf = (amounts: string[]) => amounts.reduce((total, a) => total + Number(a), 0);

/** Detail of a month, a year or the last 12 months: income and spending per category, payments, and comparison with another period. A month can be marked as checked. */
@Component({
  selector: 'app-spending',
  imports: [NgTemplateOutlet, FormsModule, RouterLink, TranslatePipe, Button, DatePicker, Message, MultiSelect, Select, SelectButton, TableModule, Tooltip, Tab, TabList, TabPanel, TabPanels, Tabs,
    AllocationDonutComponent, BarChartComponent, LineChartComponent, SpendingExportDialogComponent, SpendingForecastComponent, SpendingTilesComponent, ListSkeletonComponent, EntityAvatarComponent, CategoryIconComponent, PaymentCategoryComponent, UncategorizedLinkComponent, MoneyPipe, UtcDatePipe],
  templateUrl: './spending.component.html',
  // the tabs are narrower on a phone
  host: {'(window:resize)': 'tabList().updateInkBar()'},
})
export class SpendingComponent implements OnInit {
  private readonly spendingService = inject(SpendingService);
  private readonly brokerImageService = inject(BrokerImageService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly langChange = toSignal(this.translate.onLangChange);
  private readonly reload = new Subject<void>();

  private readonly currentYear = new Date().getFullYear();
  private readonly currentMonth = `${this.currentYear}-${pad(new Date().getMonth() + 1)}`;
  /** Year (ROLLING: the last 12 months). */
  protected readonly year = signal(this.currentYear);
  protected readonly rolling = computed(() => this.year() === ROLLING);
  /** Month of the year (1 to 12, ALL: the whole year). */
  protected readonly month = signal(new Date().getMonth() + 1);
  protected readonly wholeYear = computed(() => this.rolling() || this.month() === ALL);
  /** Months of the displayed year which started. */
  private readonly elapsed = computed(() => this.rolling() ? 12 : elapsedMonths(this.year()));
  private readonly years = computed(() => {
    const first = this.firstYear();
    return Array.from({length: this.currentYear - first + 1}, (_, i) => this.currentYear - i);
  });
  private readonly firstYear = computed(() => Math.min(this.spending()?.first_year || this.currentYear, this.currentYear));
  /** Displayed period, as the API reads it. A year in progress ends with the current month. */
  protected readonly period = computed(() => {
    if (this.rolling()) {
      return {month: this.currentMonth, months: 12};
    }
    const months = this.wholeYear() ? this.elapsed() : 1;
    return {month: `${this.year()}-${pad(this.month() || months)}`, months};
  });
  /** Addresses of the month (or the year) before and after (undefined: none). */
  protected readonly neighbors = computed(() => {
    const first = this.firstMonth();
    if (this.rolling()) {
      return {};
    }
    const [previous, next] = this.wholeYear() ? [`${this.year() - 1}`, `${this.year() + 1}`] : [addMonths(this.period().month, -1), addMonths(this.period().month, 1)];
    // a year is compared with a year, a month with a month
    const [from, to] = this.wholeYear() ? [`${this.firstYear()}`, `${this.currentYear}`] : [first, this.currentMonth];
    return {previous: previous >= from ? previous : undefined, next: next <= to ? next : undefined};
  });
  /** Year of the list to go back to (the current one by default). */
  protected readonly listYear = computed(() => this.rolling() ? ROLLING_PERIOD : this.year() === this.currentYear ? null : this.year());
  /** Period of the export: a whole year is named after it, its months to come are left out by the API. */
  protected readonly exported = computed(() => this.wholeYear() && !this.rolling() ? {month: `${this.year()}-12`, months: 12} : this.period());
  /** What the period is compared with. */
  protected readonly compare = signal(AVERAGE);
  protected readonly compareChoice = computed(() => /\d/.test(this.compare()) ? OTHER : this.compare());
  private readonly firstMonth = computed(() => `${this.firstYear()}-01`);
  protected readonly compareOptions = computed(() => {
    this.langChange();
    const {month} = this.period();
    const option = (value: string, key: string) => ({value, label: this.translate.instant(`spending.${key}`) as string});
    if (this.rolling()) {
      return [option(PREVIOUS, 'previous-rolling')];
    }
    if (this.wholeYear()) {
      return [...(this.years().includes(this.year() - 1) ? [option(PREVIOUS, 'previous-year')] : []), ...(this.otherYear() ? [option(OTHER, 'other-year')] : [])];
    }
    return [option(AVERAGE, 'average'),
      ...(addMonths(month, -1) >= this.firstMonth() ? [option(PREVIOUS, 'previous-month')] : []),
      ...(addMonths(month, -12) >= this.firstMonth() ? [option(LAST_YEAR, 'last-year')] : []),
      ...(this.otherMonth() ? [option(OTHER, 'other-month')] : [])];
  });
  /** First suggestion when a month or a year is picked by hand (undefined: there is no other one). */
  private readonly otherMonth = computed(() => [-2, 1, 2].map(n => addMonths(this.period().month, n)).find(m => m >= this.firstMonth() && m <= this.currentMonth));
  private readonly otherYear = computed(() => this.years().find(y => y !== this.year() && y !== this.year() - 1));
  /** The month or the year picked by hand, and the limits of the picker. */
  protected readonly otherDate = computed(() => {
    const [year, month] = this.compare().split('-').map(Number);
    return this.compareChoice() === OTHER ? new Date(year, (month || 1) - 1, 1) : null;
  });
  protected readonly otherLimits = computed(() => ({min: new Date(this.firstYear(), 0, 1), max: new Date()}));
  /** Period to load for the comparison: none for the average, nor without another year. */
  protected readonly comparedPeriod = computed(() => {
    const {month, months} = this.period();
    const compare = this.compare();
    if (compare === AVERAGE || !this.compareOptions().some(o => o.value === this.compareChoice())) {
      return undefined;
    }
    if (this.rolling()) {
      return {month: addMonths(month, -12), months};
    }
    if (this.wholeYear()) {
      // the same months, for a year in progress
      return {month: `${compare === PREVIOUS ? this.year() - 1 : compare}-${pad(months)}`, months};
    }
    return {month: compare === PREVIOUS ? addMonths(month, -1) : compare === LAST_YEAR ? addMonths(month, -12) : compare, months};
  });

  /** Tab of the URL, found again when coming back from a transaction. */
  protected readonly tab = signal(TABS.find(t => t === this.route.snapshot.queryParamMap.get('tab')) ?? TABS[0]);

  /** Payments listed: all of them, or only the income or the spending. */
  protected readonly kind = signal<Kind | 'all'>(KINDS.find(k => k === this.route.snapshot.queryParamMap.get('kind')) ?? 'all');
  protected readonly kinds = computed(() => {
    this.langChange();
    return [{value: 'all', label: this.translate.instant('spending.all') as string},
      ...['spending', 'income'].map(value => ({value, label: this.translate.instant(`spending.tile.${value}`) as string}))];
  });

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly spending = signal<ModelsSpending | undefined>(undefined);
  private readonly compared = signal<ModelsSpending | undefined>(undefined);
  private readonly analysis = signal<ModelsSpendingAnalysis | undefined>(undefined);
  protected readonly checking = signal(false);
  protected readonly exportDialog = signal(false);
  /** Payments of the period, money in and out together. */
  protected readonly payments = signal<ModelsSpendingPayment[]>([]);
  /** The ones of the spending. The investments are listed with them, not counted. */
  private readonly spendingPayments = computed(() => this.spendingOf(this.payments()));
  /** Payments of the month before, for the pace of the month. */
  private readonly previousPayments = signal<ModelsSpendingPayment[]>([]);
  protected readonly pageSizes = PAGE_SIZES;
  protected readonly pageSize = signal(preferredPageSize());
  /** Broker of each account, for its logo. */
  protected readonly brokers = signal(new Map<string | undefined, BrokerWithImage>());
  private readonly categories = signal<ModelsSpendingCategory[]>([]);
  /** Category whose payments are listed (undefined: all, NONE or OTHER_INCOME: without category). */
  protected readonly selected = signal<string | undefined>(undefined);

  protected readonly options = computed(() => {
    this.langChange();
    return categoryOptions(this.categories(), this.translate);
  });
  private readonly optionsById = computed(() => new Map(this.options().map(o => [o.id, o])));
  /** Index of the picked month in the spending, which starts with the year before. */
  private readonly monthIndex = computed(() => 11 + this.month());
  /** Months of the period in the spending. */
  private readonly range = computed<[number, number]>(() => this.wholeYear() ? [12, 12 + this.elapsed()] : [this.monthIndex(), this.monthIndex() + 1]);
  private readonly figuresOf = (s: ModelsSpending | undefined) => figures(s, amounts => sumOf(amounts.slice(...this.range())));
  protected readonly current = computed(() => this.figuresOf(this.spending()));
  /** What the income or the spending is compared with. A period with only the other one is worth comparing. */
  private referenceOf(kind: Kind): Figures | undefined {
    const compared = this.compared();
    if (compared) {
      return figures(compared) && (figures(this.viewOf(compared, kind)) ?? NO_FIGURES);
    }
    const [i, view] = [this.monthIndex(), this.viewOf(this.spending(), kind)];
    const totals = view?.totals ?? [];
    return this.wholeYear() ? undefined : figures(view, amounts => previousAverage(amounts.slice(i - 12, i + 1), totals.slice(i - 12, i + 1)));
  }
  /** Periods the figures are compared with: the previous month and the same one last year, or the previous year. All are loaded. */
  protected readonly tileReferences = computed(() => {
    this.langChange();
    const {month} = this.period();
    const i = this.monthIndex();
    const of = (label: string, from: number, to: number) => ({label, figures: figures(this.spending(), amounts => sumOf(amounts.slice(from, to)))});
    const short = (m: string) => this.monthLabel(m, {month: 'short', year: 'numeric'});
    if (this.wholeYear()) {
      return [of(this.rolling() ? this.translate.instant('spending.previous-rolling') as string : this.comparedLabel(`${this.year() - 1}`), 0, this.elapsed())];
    }
    return [of(short(addMonths(month, -1)), i - 1, i), of(short(addMonths(month, -12)), i - 12, i - 11)];
  });
  /** Estimated spending of the displayed month, when it is the current one. */
  protected readonly forecast = computed(() => !this.wholeYear() && this.period().month === this.currentMonth ? this.analysis()?.forecast : undefined);
  /** The income, then the spending: how much more or less, and the categories which changed. Empty without anything to compare with. */
  protected readonly comparison = computed(() => {
    const references = KINDS.map(kind => ({kind, before: this.referenceOf(kind)}));
    if (!references.some(r => r.before)) {
      return [];
    }
    return references.map(({kind, before = NO_FIGURES}) => {
      const now = this.figuresOf(this.viewOf(this.spending(), kind)) ?? NO_FIGURES;
      const {diff} = difference(now.spending, before.spending);
      return {
        kind,
        text: `spending.${kind === 'income' ? 'income.' : ''}compare-${diff > 0 ? 'more' : diff < 0 ? 'less' : 'same'}`, amount: Math.abs(diff).toFixed(2),
        // more is good news for the income only
        colors: kind === 'income' ? {less: 'bg-red-500', more: 'bg-green-500'} : {less: 'bg-green-500', more: 'bg-red-500'},
        rows: categoryChanges(now, before).map(r => ({...r, id: this.keyOf(kind, r.id), change: changeOf(r.now, r.before), now: r.now.toFixed(2), before: r.before.toFixed(2)})),
      };
    });
  });
  /** The other period as the title of a column. */
  protected readonly comparedColumn = computed(() => {
    const name = this.comparedName();
    return this.rolling() || this.comparedPeriod() ? this.capitalize(name) : this.translate.instant('spending.compare-average') as string;
  });

  /** The other period in a sentence: "your average over 12 months", "November 2026". */
  protected readonly comparedName = computed(() => {
    this.langChange();
    const period = this.comparedPeriod();
    if (this.rolling()) {
      return this.translate.instant('spending.previous-rolling-name') as string;
    }
    return period ? this.comparedLabel(this.wholeYear() ? period.month.slice(0, 4) : period.month) : this.translate.instant('spending.usual-average') as string;
  });
  private readonly checks = computed(() => new Map((this.spending()?.checks ?? []).map(c => [c.month, c])));
  /** State of the month. A year is checked from the list of its months. */
  protected readonly check = computed(() => {
    const check = this.wholeYear() ? undefined : this.checks().get(this.period().month);
    return {state: !check ? 'none' : check.changed ? 'changed' : 'done', at: check?.checked_at};
  });
  protected readonly uncategorized = computed(() => this.payments().filter(p => p.counted && !p.category_id).length);
  protected readonly payees = computed(() => topPayees(this.spendingPayments()).map(p => ({...p, amount: p.amount.toFixed(2)})));
  protected readonly biggest = computed(() => this.spendingPayments().filter(p => p.counted && Number(p.converted) > 0)
    .sort((a, b) => Number(b.converted) - Number(a.converted)).slice(0, 5));
  protected readonly canCheck = computed(() => !this.wholeYear() && !this.loading() && !!this.spending()?.account_count);
  /** The income then the spending: a row for the total, then one per category with something to show. */
  protected readonly rows = computed(() => KINDS.flatMap(kind => {
    const s = this.viewOf(this.spending(), kind);
    const totals = s?.totals ?? [];
    const total = this.figuresOf(s)?.spending ?? 0;
    const row = (id: string | undefined, amounts: string[]) => {
      const period = amounts.slice(...this.range());
      const amount = sumOf(period);
      return {kind, id, amount: amount.toFixed(2), share: id !== undefined && total > 0 && amount >= 0 ? Math.round(amount * 100 / total) : undefined,
        average: monthlyAverage(period, totals.slice(...this.range()))?.toFixed(2)};
    };
    const months = (s?.months ?? []).slice(...this.range());
    // the investments are never counted as spending, and the income has no budget
    const budgets = new Map((kind === 'income' ? [] : this.categories()).filter(c => c.key !== 'investments').map(c => [c.id, c.budgets]));
    const spent = s?.categories ?? [];
    // a budget is listed even when nothing was ever spent on it
    const unspent = [...budgets.keys()].filter(id => !spent.some(c => c.category_id === id)).map(id => ({category_id: id, amounts: totals.map(() => '0')}));
    const categories = [...spent, ...unspent].map(c => ({...row(this.keyOf(kind, c.category_id), c.amounts ?? []),
      budget: periodBudget(budgets.get(c.category_id ?? NONE), months, (c.amounts ?? []).slice(...this.range()))})).filter(r => r.budget || Number(r.amount) !== 0)
      .sort((a, b) => Number(b.amount) - Number(a.amount));
    return categories.length ? [{...row(undefined, totals), budget: undefined}, ...categories] : [];
  }));
  protected readonly hasBudget = computed(() => this.rows().some(r => r.budget));
  protected readonly unsortedIncome = computed(() => this.rows().some(r => r.id === OTHER_INCOME));
  /** Share of each category in the spending of the month. */
  protected readonly distribution = computed(() => {
    const spent = this.rows().filter(r => r.kind === 'spending' && r.id !== undefined && Number(r.amount) > 0);
    const total = sumOf(spent.map(r => r.amount));
    return {total: total.toFixed(2), items: spent.map(r => ({id: r.id, label: this.label(r.id!), value: r.amount, weight: `${Number(r.amount) * 100 / total}`}))};
  });
  /** Spending of the month added up day by day (up to today), next to the month before. */
  protected readonly pace = computed(() => {
    this.langChange();
    const {month} = this.period();
    const previous = addMonths(month, -1);
    const days = Math.max(daysOf(month), daysOf(previous));
    const line = (m: string, payments: ModelsSpendingPayment[], until?: number) => ({key: m, label: this.monthLabel(m, {month: 'long', year: 'numeric'}), values: cumulativeSpending(payments, m, until)});
    return {
      dates: Array.from({length: days}, (_, i) => `${i + 1}`),
      lines: [{...line(month, this.spendingPayments(), month === this.currentMonth ? new Date().getDate() : undefined), color: SERIES[0]},
        {...line(previous, this.spendingOf(this.previousPayments())), color: OTHERS_COLOR, dashed: true}],
    };
  });
  /** The chart of the year: the months stacked, or one line per category. */
  protected readonly chartView = signal<'stacked' | 'lines'>('stacked');
  protected readonly chartViews = computed(() => {
    this.langChange();
    return ['stacked', 'lines'].map(value => ({value, label: this.translate.instant(`spending.view-${value}`) as string}));
  });
  /** Categories hidden from the chart, by its list or its legend. The table and the payments keep them all. */
  private readonly hidden = signal<string[]>([]);
  /** Spending of the year, up to now. */
  private readonly chartRange = computed(() => [12, 12 + this.elapsed()]);
  private readonly series = computed(() => {
    this.langChange();
    return this.seriesOf(this.hidden());
  });
  /** Choices of the list of the chart, and those which are visible. */
  protected readonly chartOptions = computed(() => this.series().flatMap(x => x.categories).map(({id}) => ({id, label: this.label(id), icon: this.icon(id)})));
  protected readonly charted = computed(() => this.chartOptions().map(o => o.id).filter(id => !this.hidden().includes(id)));
  /** The selected category, when it is one of the spending of the year. */
  protected readonly chartSelected = computed(() => this.chartOptions().find(o => o.id === this.selected())?.id);
  /** Bars of the year: the visible categories, or the selected one alone. */
  protected readonly chart = computed(() => {
    const selected = this.chartSelected();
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
  protected readonly chartLines = computed(() => {
    const {rows, legends, colors} = this.chart();
    return legends.map((label, i) => ({key: `${i}`, label, color: colors[i], values: rows.map(row => row.parts[i])}));
  });
  protected readonly chartDates = computed(() => this.chart().rows.map(row => row.label));
  protected readonly shownPayments = computed(() => {
    const [kind, selected] = [this.kind(), this.selected()];
    return this.payments().map(p => ({...p, income: isIncome(p, this.categories())}))
      .filter(p => kind === 'all' || p.income === (kind === 'income'))
      .filter(p => selected === undefined || (p.counted || p.income) && this.keyOf(p.income ? 'income' : 'spending', p.category_id) === selected);
  });

  protected readonly capitalize = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);
  protected readonly tabList = viewChild.required(TabList);

  constructor() {
    // the count of the payments tab moves the tabs once loaded: the line under the active one has to follow
    afterRenderEffect(() => {
      this.uncategorized();
      this.tabList().updateInkBar();
    });
  }

  ngOnInit(): void {
    this.reload.pipe(
      switchMap(() => forkJoin({
        // the chart shows the year, and the average needs the one before
        spending: this.spendingService.getSpending(this.rolling() ? this.currentMonth : `${this.year()}-12`, 24),
        payments: this.spendingService.listSpendingPayments(this.period().month, this.period().months),
        previous: this.wholeYear() ? of([]) : this.spendingService.listSpendingPayments(addMonths(this.period().month, -1), 1),
        compared: this.comparedPeriod() ? this.spendingService.getSpending(this.comparedPeriod()!.month, this.comparedPeriod()!.months) : of(undefined),
        categories: this.spendingService.listSpendingCategories(),
        // the rest of the page does without it
        analysis: this.period().month === this.currentMonth && !this.wholeYear() ? this.spendingService.getSpendingAnalysis().pipe(catchError(() => of(undefined))) : of(undefined),
      }).pipe(catchError(() => of(undefined)))),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(r => {
      this.failed.set(!r);
      this.loading.set(false);
      if (r) {
        const first = !this.spending();
        this.spending.set(r.spending);
        this.compared.set(r.compared);
        this.payments.set(r.payments);
        this.previousPayments.set(r.previous);
        this.categories.set(r.categories);
        this.analysis.set(r.analysis);
        // the years to compare with are only known now
        if (first && this.wholeYear()) {
          this.resetCompare();
          if (this.comparedPeriod()) {
            this.reload.next();
          }
        }
      }
    });
    this.route.paramMap.pipe(takeUntilDestroyed(this.destroyRef)).subscribe(params => {
      const period = parsePeriod(params.get('period'));
      if (!period) {
        void this.router.navigate(['/dashboard/cash-flow'], {replaceUrl: true});
        return;
      }
      this.year.set(period.year);
      this.month.set(period.month);
      this.selected.set(undefined);
      this.resetCompare();
      this.load();
    });
    // the page does not wait for the logos, nor fail without them
    this.brokerImageService.getAccountsWithImages(true).pipe(catchError(() => of([])), takeUntilDestroyed(this.destroyRef))
      .subscribe(accounts => this.brokers.set(new Map(accounts.map(a => [a.id, a.broker]))));
  }

  protected load(): void {
    this.loading.set(true);
    this.reload.next();
  }

  protected onKind(kind: Kind | 'all'): void {
    this.kind.set(kind);
    this.selected.set(undefined);
    this.setQuery({kind: kind === 'all' ? null : kind});
  }

  /** The income is read in place of the spending: both work the same way. */
  private viewOf(s: ModelsSpending | undefined, kind: Kind): ModelsSpending | undefined {
    return s && kind === 'income' ? incomeView(s) : s;
  }

  private spendingOf(payments: ModelsSpendingPayment[]): ModelsSpendingPayment[] {
    return payments.filter(p => !isIncome(p, this.categories()));
  }

  /** Key of a category, or of the payments without any: the ones of the income have their own. */
  private keyOf(kind: Kind, id: string | undefined): string {
    return id || (kind === 'income' ? OTHER_INCOME : NONE);
  }

  /** Opens the month or the year before or after, on the same tab. */
  protected open(period: string | undefined): void {
    void this.router.navigate(['/dashboard/cash-flow', period], {queryParamsHandling: 'preserve'});
  }

  /** A month or a year picked by hand does not follow the period. */
  private resetCompare(): void {
    if (this.wholeYear()) {
      this.compare.set(!this.rolling() && !this.years().includes(this.year() - 1) && this.otherYear() ? `${this.otherYear()}` : PREVIOUS);
    } else if (!this.compareOptions().some(o => o.value === this.compare())) {
      this.compare.set(AVERAGE);
    }
  }

  protected onCompareChange(value: string): void {
    this.compare.set(value !== OTHER ? value : this.wholeYear() ? `${this.otherYear()}` : this.otherMonth() ?? AVERAGE);
    this.reload.next();
  }

  protected onOtherDate(date: Date | null): void {
    if (date) {
      this.compare.set(this.wholeYear() ? `${date.getFullYear()}` : `${date.getFullYear()}-${pad(date.getMonth() + 1)}`);
      this.reload.next();
    }
  }

  protected onPage(rows: number): void {
    if (rows !== this.pageSize()) {
      this.pageSize.set(rows);
      savePageSize(rows);
    }
  }

  /** Marks the month as checked or not. */
  protected setChecked(checked: boolean): void {
    this.checking.set(true);
    this.spendingService.setSpendingChecks({...this.period(), checked}).pipe(finalize(() => this.checking.set(false))).subscribe({
      next: () => this.reload.next(),
      error: e => handleErrors(e, this.notificationService),
    });
  }

  protected onTab(tab: string | number | undefined): void {
    this.tab.set(`${tab}`);
    this.setQuery({tab: tab === TABS[0] ? null : tab});
  }

  private setQuery(queryParams: Record<string, unknown>): void {
    void this.router.navigate([], {relativeTo: this.route, queryParams, queryParamsHandling: 'merge', replaceUrl: true});
  }

  /** Picks a category and lists its payments, or shows them all again. */
  protected toggle(id: string): void {
    this.selected.update(current => current === id ? undefined : id);
    if (this.selected() !== undefined) {
      this.kind.set('all');
      this.tab.set('payments');
      this.setQuery({tab: 'payments', kind: null});
    }
  }

  /** Series of the chart of the year without the hidden categories. */
  private seriesOf(hidden: string[]) {
    const categories = (this.spending()?.categories ?? []).map(c => ({id: c.category_id ?? NONE, amounts: (c.amounts ?? []).slice(...this.chartRange())}));
    return chartSeries(categories, hidden).map(x => {
      const visible = x.categories.filter(c => !hidden.includes(c.id));
      return {
        ...x, visible, color: x.color === undefined ? OTHERS_COLOR : SERIES[x.color],
        label: x.categories.length === 1 ? this.label(x.categories[0].id)
          : this.translate.instant('spending.others', {count: (x.hidden ? x.categories : visible).length}) as string,
      };
    });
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
    return this.optionsById().get(id)?.label ?? this.translate.instant(id === OTHER_INCOME ? 'spending.other-income' : 'spending.uncategorized');
  }

  protected icon(id: string): string {
    return this.optionsById().get(id)?.icon ?? (id === OTHER_INCOME ? '💰' : '❔');
  }

  /** Title of the displayed period: "December 2026", "2026" or "Last 12 months". */
  protected periodLabel(): string {
    return this.rolling() ? this.translate.instant('spending.rolling') as string : this.wholeYear() ? `${this.year()}` : this.monthLabel(this.period().month, {month: 'long', year: 'numeric'});
  }

  protected lang(): string {
    return this.translate.getCurrentLang() ?? 'en';
  }

  /** "November 2026", "2025", or "January – June 2025" next to a year in progress. */
  private comparedLabel(period: string): string {
    return period.length > 4 ? this.monthLabel(period, {month: 'long', year: 'numeric'}) : yearLabel(period, elapsedMonths(this.year()), this.lang());
  }

  private monthLabel(month: string, format: Intl.DateTimeFormatOptions): string {
    return monthLabel(month, this.lang(), format);
  }
}

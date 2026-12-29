import {NgTemplateOutlet} from '@angular/common';
import {HttpResponse} from '@angular/common/http';
import {afterRenderEffect, Component, computed, DestroyRef, DOCUMENT, inject, OnInit, signal, viewChild} from '@angular/core';
import {takeUntilDestroyed, toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {ActivatedRoute, Router, RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, finalize, forkJoin, of, Subject, switchMap} from 'rxjs';
import {MenuItem} from 'primeng/api';
import {Button} from 'primeng/button';
import {DatePicker} from 'primeng/datepicker';
import {Message} from 'primeng/message';
import {MultiSelect} from 'primeng/multiselect';
import {Select} from 'primeng/select';
import {SelectButton} from 'primeng/selectbutton';
import {TableModule} from 'primeng/table';
import {Tab, TabList, TabPanel, TabPanels, Tabs} from 'primeng/tabs';
import {Tooltip} from 'primeng/tooltip';
import {ExportService, ModelsSpending, ModelsSpendingAnalysis, ModelsSpendingCategory, ModelsSpendingPayment, SpendingService} from '@core/api';
import {AllocationDonutComponent} from '@modules/dashboard/pages/overview/allocation-donut.component';
import {PAGE_SIZES, preferredPageSize, savePageSize} from '@modules/dashboard/transactions/utils/transaction-filters';
import {exportFilename} from '@modules/dashboard/transactions/utils/transaction-export';
import {BarChartComponent} from '@shared/components/charts/bar-chart.component';
import {LineChartComponent} from '@shared/components/charts/line-chart.component';
import {RowMenuComponent} from '@shared/components/row-menu/row-menu.component';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {EntityAvatarComponent} from '@shared/components/entity-avatar/entity-avatar.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {BrokerImageService, BrokerWithImage} from '@shared/services/broker-image.service';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors} from '@shared/utils/errors';
import {CategoryIconComponent} from '../components/category-icon.component';
import {PaymentCategoryComponent} from '../components/payment-category.component';
import {SpendingAnalysisComponent} from '../components/spending-analysis.component';
import {SpendingEvolutionComponent} from '../components/spending-evolution.component';
import {SpendingExportDialogComponent, SpendingExportFormat} from '../components/spending-export-dialog.component';
import {UncategorizedLinkComponent} from '../components/uncategorized-link.component';
import {addMonths, categoryChanges, categoryOptions, chartSeries, cumulativeSpending, daysOf, difference, elapsedMonths, Figures, figures, incomePayments, incomeView, isIncome, monthLabel, monthlyAverage,
  periodBudget, previousAverage, SERIES, topPayees} from '../spending-utils';

/** Value of the "automatic" choice of a payment, and key of the payments without category. */
const NONE = '';
/** Value of the "all months" choice. */
const ALL = 0;
/** Value of the "last 12 months" choice of the years. */
const ROLLING = 0;
/** What a period is compared with, besides a month (YYYY-MM) or a year (YYYY): both ones move with the period. */
const AVERAGE = 'average';
const PREVIOUS = 'previous';
const LAST_YEAR = 'last-year';
/** Choice of a month or a year by hand. */
const OTHER = 'other';

const TABS = ['overview', 'comparison', 'analysis', 'payments'];
/** Color of the small categories grouped in the chart. */
const OTHERS_COLOR = 'var(--p-surface-400, #a1a1aa)';

const NO_FIGURES: Figures = {income: 0, spending: 0, invested: 0, categories: new Map()};

const pad = (month: number) => String(month).padStart(2, '0');
const sumOf = (amounts: string[]) => amounts.reduce((total, a) => total + Number(a), 0);

/** Recap of a month or a year: income and spending per category, comparison with another period, and payments. Each month can be marked as checked. */
@Component({
  selector: 'app-spending',
  imports: [NgTemplateOutlet, FormsModule, RouterLink, TranslatePipe, Button, DatePicker, Message, MultiSelect, Select, SelectButton, TableModule, Tooltip, Tab, TabList, TabPanel, TabPanels, Tabs,
    AllocationDonutComponent, BarChartComponent, LineChartComponent, SpendingAnalysisComponent, SpendingEvolutionComponent, SpendingExportDialogComponent, ListSkeletonComponent, RowMenuComponent, EntityAvatarComponent, CategoryIconComponent, PaymentCategoryComponent, UncategorizedLinkComponent, MoneyPipe, UtcDatePipe],
  templateUrl: './spending.component.html',
  // the tabs are narrower on a phone
  host: {'(window:resize)': 'tabList().updateInkBar()'},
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
  protected readonly firstYear = computed(() => Math.min(this.spending()?.first_year || this.currentYear, this.currentYear));
  protected readonly yearOptions = computed(() => {
    this.langChange();
    return [...this.years().map(y => ({value: y, label: `${y}`})), {value: ROLLING, label: this.translate.instant('spending.rolling') as string}];
  });
  protected readonly months = computed(() => {
    this.langChange();
    return [{value: ALL, label: this.translate.instant('spending.all-months') as string},
      ...Array.from({length: this.elapsed()}, (_, i) => {
        const month = `${this.year()}-${pad(i + 1)}`;
        return {value: i + 1, label: this.monthLabel(month, {month: 'long'}) + (this.checks().get(month)?.changed === false ? ' ✓' : '')};
      })];
  });
  /** Displayed period, as the API reads it. A year in progress ends with the current month. */
  private readonly period = computed(() => {
    if (this.rolling()) {
      return {month: this.currentMonth, months: 12};
    }
    const months = this.wholeYear() ? this.elapsed() : 1;
    return {month: `${this.year()}-${pad(this.month() || months)}`, months};
  });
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
  private readonly comparedPeriod = computed(() => {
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

  /** Whether the categories, the comparison and the payments are the ones of the income, not of the spending. */
  protected readonly income = signal(this.route.snapshot.queryParamMap.get('kind') === 'income');
  protected readonly kinds = computed(() => {
    this.langChange();
    return [{value: false, label: this.translate.instant('spending.tile.spending') as string}, {value: true, label: this.translate.instant('spending.tile.income') as string}];
  });

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly spending = signal<ModelsSpending | undefined>(undefined);
  private readonly compared = signal<ModelsSpending | undefined>(undefined);
  /** The displayed kind, both read the same way: the income in place of the spending. */
  private readonly shown = computed(() => this.viewOf(this.spending()));
  protected readonly analysis = signal<ModelsSpendingAnalysis | undefined>(undefined);
  protected readonly checking = signal(false);
  protected readonly exporting = signal<SpendingExportFormat | undefined>(undefined);
  protected readonly exportDialog = signal(false);
  private readonly payments = signal<ModelsSpendingPayment[]>([]);
  /** Payments of the displayed kind. The investments are listed with the spending. */
  protected readonly kindPayments = computed(() => this.paymentsOf(this.payments()));
  /** Payments of the month before, for the pace of the month. */
  private readonly previousPayments = signal<ModelsSpendingPayment[]>([]);
  protected readonly pageSizes = PAGE_SIZES;
  protected readonly pageSize = signal(preferredPageSize());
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
  private readonly range = computed<[number, number]>(() => this.wholeYear() ? [12, 12 + this.elapsed()] : [this.monthIndex(), this.monthIndex() + 1]);
  private readonly figuresOf = (s: ModelsSpending | undefined) => figures(s, amounts => sumOf(amounts.slice(...this.range())));
  private readonly current = computed(() => this.figuresOf(this.spending()));
  protected readonly reference = computed(() => {
    const compared = this.compared();
    if (compared) {
      // a period with payments but no income is worth comparing
      return figures(compared) && (figures(this.viewOf(compared)) ?? NO_FIGURES);
    }
    const [i, totals] = [this.monthIndex(), this.shown()?.totals ?? []];
    return this.wholeYear() ? undefined
      : figures(this.shown(), amounts => previousAverage(amounts.slice(i - 12, i + 1), totals.slice(i - 12, i + 1)));
  });
  /** Periods the figures are compared with: the previous month and the same one last year, or the previous year. All are loaded. */
  private readonly tileReferences = computed(() => {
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
  /** Income, spending, savings and investments of the period, with their changes. `better` is undefined when a change is neither good nor bad. */
  protected readonly tiles = computed(() => {
    const now = this.current();
    const saved = (f: Figures) => f.income - f.spending;
    const tile = (key: string, value: (f: Figures) => number, good: number, hint = '') => {
      const amount = now ? value(now) : 0;
      return {key, amount: amount.toFixed(2), hint, changes: this.tileReferences().flatMap(({label, figures: before}) => {
        if (!before) {
          return [];
        }
        const {diff} = difference(amount, value(before));
        return [{label, ...this.change(amount, value(before)), better: diff * good === 0 ? undefined : diff * good > 0}];
      })};
    };
    const rate = now && now.income > 0 ? `${Math.round(saved(now) * 100 / now.income)} %` : '';
    return [tile('income', f => f.income, 1), tile('spending', f => f.spending, -1), tile('saved', saved, 1, rate), tile('invested', f => f.invested, 0)];
  });
  /** Estimated spending of the displayed month, when it is the current one. */
  protected readonly forecast = computed(() => !this.wholeYear() && this.period().month === this.currentMonth ? this.analysis()?.forecast : undefined);
  protected readonly comparison = computed(() => {
    const before = this.reference();
    if (!before) {
      return undefined;
    }
    const now = this.figuresOf(this.shown()) ?? NO_FIGURES;
    const {diff} = difference(now.spending, before.spending);
    return {
      total: {key: diff > 0 ? 'more' : diff < 0 ? 'less' : 'same', amount: Math.abs(diff).toFixed(2)},
      rows: categoryChanges(now, before).map(r => ({...r, change: this.change(r.now, r.before), now: r.now.toFixed(2), before: r.before.toFixed(2)})),
    };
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
  /** One row per month of the year, or of the last 12 months. */
  protected readonly monthRows = computed(() => {
    this.langChange();
    const s = this.spending();
    return (s?.months ?? []).slice(12, 12 + this.elapsed()).map((month, i) => {
      const at = (amounts?: string[]) => amounts?.[12 + i] ?? '0';
      const check = this.checks().get(month);
      return {month, label: this.monthLabel(month, this.rolling() ? {month: 'long', year: 'numeric'} : {month: 'long'}), income: at(s?.income), spending: at(s?.totals),
        saved: (Number(at(s?.income)) - Number(at(s?.totals))).toFixed(2), invested: at(s?.invested),
        check: !check ? 'none' : check.changed ? 'changed' : 'done'};
    });
  });
  protected readonly uncategorized = computed(() => this.payments().filter(p => p.counted && !p.category_id).length);
  protected readonly payees = computed(() => topPayees(this.kindPayments()).map(p => ({...p, amount: p.amount.toFixed(2)})));
  protected readonly biggest = computed(() => this.kindPayments().filter(p => p.counted && Number(p.converted) > 0)
    .sort((a, b) => Number(b.converted) - Number(a.converted)).slice(0, 5));
  /** A month is checked from the menu of the header, a year from its table. */
  protected readonly canCheck = computed(() => !this.wholeYear() && !this.loading() && !!this.spending()?.account_count);
  /** Menu of the header. */
  protected readonly actions = computed<MenuItem[]>(() => {
    this.langChange();
    const state = this.check().state;
    const item = (key: string, icon: string, command: () => void) => ({label: this.translate.instant(`spending.${key}`) as string, icon: `pi ${icon}`, command});
    return [
      ...this.canCheck() && state !== 'done' ? [item(state === 'changed' ? 'check.again' : 'check.mark', 'pi-check', () => this.setChecked(true))] : [],
      ...this.canCheck() && state !== 'none' ? [item('check.undo', 'pi-times', () => this.setChecked(false))] : [],
      item('export', 'pi-download', () => this.exportDialog.set(true)),
    ];
  });
  /** One row per category with something to show, then the total (without id). */
  protected readonly rows = computed(() => {
    const s = this.shown();
    const totals = s?.totals ?? [];
    const total = this.figuresOf(s)?.spending ?? 0;
    const row = (id: string | undefined, amounts: string[]) => {
      const period = amounts.slice(...this.range());
      const amount = sumOf(period);
      return {id, amount: amount.toFixed(2), share: total > 0 && amount >= 0 ? Math.round(amount * 100 / total) : undefined,
        average: monthlyAverage(period, totals.slice(...this.range()))?.toFixed(2)};
    };
    const months = (s?.months ?? []).slice(...this.range());
    // the investments are never counted as spending, and the income has no budget
    const budgets = new Map((this.income() ? [] : this.categories()).filter(c => c.key !== 'investments').map(c => [c.id, c.budgets]));
    const spent = s?.categories ?? [];
    // a budget is listed even when nothing was ever spent on it
    const unspent = [...budgets.keys()].filter(id => !spent.some(c => c.category_id === id)).map(id => ({category_id: id, amounts: totals.map(() => '0')}));
    const categories = [...spent, ...unspent].map(c => ({...row(c.category_id ?? NONE, c.amounts ?? []),
      budget: periodBudget(budgets.get(c.category_id ?? NONE), months, (c.amounts ?? []).slice(...this.range()))})).filter(r => r.budget || Number(r.amount) !== 0)
      .sort((a, b) => Number(b.amount) - Number(a.amount));
    return categories.length ? [...categories, {...row(undefined, totals), budget: undefined}] : [];
  });
  protected readonly hasBudget = computed(() => this.rows().some(r => r.budget));
  /** Share of each category in the month. */
  protected readonly distribution = computed(() => {
    const spent = this.rows().filter(r => r.id !== undefined && Number(r.amount) > 0);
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
      lines: [{...line(month, this.kindPayments(), month === this.currentMonth ? new Date().getDate() : undefined), color: SERIES[0]},
        {...line(previous, this.paymentsOf(this.previousPayments())), color: OTHERS_COLOR, dashed: true}],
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
  protected readonly chartLines = computed(() => {
    const {rows, legends, colors} = this.chart();
    return legends.map((label, i) => ({key: `${i}`, label, color: colors[i], values: rows.map(row => row.parts[i])}));
  });
  protected readonly chartDates = computed(() => this.chart().rows.map(row => row.label));
  protected readonly shownPayments = computed(() => {
    const id = this.selected();
    return id === undefined ? this.kindPayments() : this.kindPayments().filter(p => p.counted && (p.category_id ?? NONE) === id);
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
        analysis: this.spendingService.getSpendingAnalysis().pipe(catchError(() => of(undefined))),
      }).pipe(catchError(() => of(undefined)))),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(r => {
      this.failed.set(!r);
      this.loading.set(false);
      if (r) {
        this.spending.set(r.spending);
        this.compared.set(r.compared);
        this.payments.set(r.payments);
        this.previousPayments.set(r.previous);
        this.categories.set(r.categories);
        this.analysis.set(r.analysis);
      }
    });
    this.load();
    // the page does not wait for the logos, nor fail without them
    this.brokerImageService.getAccountsWithImages(true).pipe(catchError(() => of([])), takeUntilDestroyed(this.destroyRef))
      .subscribe(accounts => this.brokers.set(new Map(accounts.map(a => [a.id, a.broker]))));
  }

  protected refresh(): void {
    this.reload.next();
  }

  protected load(): void {
    this.loading.set(true);
    this.reload.next();
  }

  protected onKindChange(income: boolean): void {
    this.income.set(income);
    this.selected.set(undefined);
    this.hidden.set([]);
    void this.router.navigate([], {relativeTo: this.route, queryParams: {kind: income ? 'income' : null}, queryParamsHandling: 'merge', replaceUrl: true});
  }

  private viewOf(s: ModelsSpending | undefined): ModelsSpending | undefined {
    return s && this.income() ? incomeView(s) : s;
  }

  private paymentsOf(payments: ModelsSpendingPayment[]): ModelsSpendingPayment[] {
    return this.income() ? incomePayments(payments, this.categories()) : payments.filter(p => !isIncome(p, this.categories()));
  }

  /** Key of a text which differs between the spending and the income. */
  protected text(key: string): string {
    return `spending.${this.income() ? 'income.' : ''}${key}`;
  }

  protected onYearChange(year: number): void {
    this.year.set(year);
    if (this.month() > this.elapsed()) {
      this.month.set(ALL);
    }
    this.onPeriodChange();
  }

  protected onMonthChange(month: number): void {
    this.month.set(month);
    this.onPeriodChange();
  }

  /** From the table of the year. */
  protected openMonth(month: string): void {
    this.year.set(Number(month.slice(0, 4)));
    this.onMonthChange(Number(month.slice(5)));
  }

  private onPeriodChange(): void {
    this.selected.set(undefined);
    // a month or a year picked by hand does not follow
    if (this.wholeYear()) {
      this.compare.set(!this.rolling() && !this.years().includes(this.year() - 1) && this.otherYear() ? `${this.otherYear()}` : PREVIOUS);
    } else if (!this.compareOptions().some(o => o.value === this.compare())) {
      this.compare.set(AVERAGE);
    }
    this.load();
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

  /** Marks the month, or every month of the year, as checked or not. */
  protected setChecked(checked: boolean): void {
    this.checking.set(true);
    this.spendingService.setSpendingChecks({...this.period(), checked}).pipe(finalize(() => this.checking.set(false))).subscribe({
      next: () => this.reload.next(),
      error: e => handleErrors(e, this.notificationService),
    });
  }

  protected export(format: SpendingExportFormat): void {
    this.exporting.set(format);
    // a whole year is named after it: its months to come are left out by the API
    const [month, months] = this.wholeYear() && !this.rolling() ? [`${this.year()}-12`, 12] : [this.period().month, this.period().months];
    this.exportService.exportSpending(format, month, months, this.comparedPeriod()?.month, this.lang(), 'response').pipe(finalize(() => this.exporting.set(undefined))).subscribe({
      next: (response: HttpResponse<Blob>) => {
        const url = URL.createObjectURL(response.body!);
        const link = this.document.createElement('a');
        link.href = url;
        link.download = exportFilename(response.headers.get('Content-Disposition'), format, undefined, 'spending');
        link.click();
        URL.revokeObjectURL(url);
        this.exportDialog.set(false);
      },
      error: e => e.status === 501 ? this.notificationService.showToastError('spending.errors.export-pdf-unavailable') : handleErrors(e, this.notificationService),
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

  /** Series of the chart of the year without the hidden categories. */
  private seriesOf(hidden: string[]) {
    const categories = (this.shown()?.categories ?? []).map(c => ({id: c.category_id ?? NONE, amounts: (c.amounts ?? []).slice(...this.chartRange())}));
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
    return this.optionsById().get(id)?.label ?? this.translate.instant(this.income() ? 'spending.other-income' : 'spending.uncategorized');
  }

  protected icon(id: string): string {
    return this.optionsById().get(id)?.icon ?? (this.income() ? '💰' : '❔');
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
    return monthLabel(month, this.lang(), format);
  }
}

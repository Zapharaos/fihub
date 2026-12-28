import {NgTemplateOutlet} from '@angular/common';
import {Component, computed, DestroyRef, inject, OnInit, signal} from '@angular/core';
import {takeUntilDestroyed, toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, forkJoin, of, Subject, switchMap} from 'rxjs';
import {Button} from 'primeng/button';
import {Message} from 'primeng/message';
import {MultiSelect} from 'primeng/multiselect';
import {Select} from 'primeng/select';
import {TableModule} from 'primeng/table';
import {ModelsSpending, ModelsSpendingCategory, ModelsSpendingPayment, SpendingService} from '@core/api';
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
import {budgetProgress, categoryOptions, chartSeries, compareYears, elapsedMonths, previousAverage} from '../spending-utils';

/** Value of the "automatic" choice of a payment, and key of the payments without category. */
const NONE = '';
/** Value of the "all months" choice. */
const ALL = 0;
/** Color of the small categories grouped in the chart. */
/** Checked for color blindness in this order. */
const COLORS = [...SERIES_COLORS.slice(0, 5), '#84cc16', '#d946ef'];
const OTHERS_COLOR = 'var(--p-surface-400, #a1a1aa)';

const pad = (month: number) => String(month).padStart(2, '0');

/** Spending per category of a month (next to the previous one) or of a year (next to the one before), and its payments. */
@Component({
  selector: 'app-spending',
  imports: [NgTemplateOutlet, FormsModule, RouterLink, TranslatePipe, Button, Message, MultiSelect, Select, TableModule, BarChartComponent, ListSkeletonComponent, EntityAvatarComponent, CategoryIconComponent, PaymentCategoryComponent, MoneyPipe, UtcDatePipe],
  templateUrl: './spending.component.html',
})
export class SpendingComponent implements OnInit {
  private readonly spendingService = inject(SpendingService);
  private readonly brokerImageService = inject(BrokerImageService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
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
      ...Array.from({length: elapsedMonths(this.year())}, (_, i) => ({value: i + 1, label: this.monthLabel(`2000-${pad(i + 1)}`, {month: 'long'})}))];
  });

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly spending = signal<ModelsSpending | undefined>(undefined);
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
  /** Titles of the amounts of a row: the month before and the month, or the year before (its same months) and the year. */
  protected readonly columns = computed(() => {
    this.langChange();
    const months = this.spending()?.months ?? [];
    if (!months.length) {
      return [];
    }
    const short = (month: string) => this.monthLabel(month, {month: 'short', year: '2-digit'});
    if (!this.wholeYear()) {
      return months.slice(this.monthIndex() - 1, this.monthIndex() + 1).map(short);
    }
    const elapsed = elapsedMonths(this.year());
    return [0, 12].map(start => elapsed === 12 ? `${this.year() - (start ? 0 : 1)}`
      : elapsed === 1 ? short(months[start]) : `${short(months[start])} – ${short(months[start + elapsed - 1])}`);
  });
  /** Monthly budgets by category: none for a whole year, nor for the investments, never counted as spending. */
  private readonly budgets = computed(() => new Map(this.wholeYear() ? [] : this.categories().filter(c => c.budget && c.key !== 'investments').map(c => [c.id!, c.budget!])));
  protected readonly hasBudget = computed(() => this.budgets().size > 0);
  /** One row per category with something to show, then the total (without id). */
  protected readonly rows = computed(() => {
    const s = this.spending();
    const totals = s?.totals ?? [];
    const row = (id: string | undefined, amounts: string[]) => ({id, ...(this.wholeYear() ? this.yearRow(amounts, totals) : this.monthRow(amounts, totals))});
    const budgets = this.budgets();
    const spent = s?.categories ?? [];
    // a budget is listed even when nothing was ever spent on it
    const unspent = [...budgets.keys()].filter(id => !spent.some(c => c.category_id === id)).map(id => ({category_id: id, amounts: totals.map(() => '0')}));
    const categories = [...spent, ...unspent].map(c => {
      const r = row(c.category_id ?? NONE, c.amounts ?? []);
      const budget = budgets.get(r.id ?? NONE);
      return {...r, budget: budget ? budgetProgress(budget, r.amounts[1]) : undefined};
    }).filter(r => r.budget || [...r.amounts, r.average].some(a => Number(a ?? 0) !== 0))
      .sort((a, b) => Number(b.amounts[1]) - Number(a.amounts[1]));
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
  /** Names of the categories grouped in the chart. */
  protected readonly grouped = computed(() => {
    const others = this.series().find(x => x.categories.length > 1);
    return this.selected() === undefined && others ? others.categories.filter(c => others.hidden || others.visible.includes(c)).map(c => this.label(c.id)).join(', ') : '';
  });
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
        // the chart shows the year, and the table compares with the one before
        spending: this.spendingService.getSpending(`${this.year()}-12`, 24),
        payments: this.spendingService.listSpendingPayments(this.lastMonth(), this.wholeYear() ? 12 : 1),
        categories: this.spendingService.listSpendingCategories(),
      }).pipe(catchError(() => of(undefined)))),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(r => {
      this.failed.set(!r);
      this.loading.set(false);
      if (r) {
        this.spending.set(r.spending);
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
    this.load();
  }

  protected toggle(id: string): void {
    this.selected.update(current => current === id ? undefined : id);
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
    return this.wholeYear() ? `${this.year()}` : this.monthLabel(this.lastMonth(), {month: 'long', year: 'numeric'});
  }

  protected lang(): string {
    return this.translate.getCurrentLang() ?? 'en';
  }

  private lastMonth(): string {
    return `${this.year()}-${pad(this.month() || 12)}`;
  }

  private monthLabel(month: string, format: Intl.DateTimeFormatOptions): string {
    return new Intl.DateTimeFormat(this.lang(), {...format, timeZone: 'UTC'}).format(new Date(`${month}-01T00:00:00Z`));
  }

  private monthRow(amounts: string[], totals: string[]) {
    const i = this.monthIndex();
    const average = previousAverage(amounts.slice(i - 12, i + 1), totals.slice(i - 12, i + 1));
    return this.row(amounts.slice(i - 1, i + 1), average, average === undefined ? undefined : Number(amounts[i]) - average);
  }

  private yearRow(amounts: string[], totals: string[]) {
    const {previous, current, average, change} = compareYears(amounts, totals, elapsedMonths(this.year()));
    return this.row([previous.toFixed(2), current.toFixed(2)], average, change);
  }

  private row(amounts: string[], average: number | undefined, change: number | undefined) {
    return {amounts, average: average?.toFixed(2), change: change?.toFixed(2), more: (change ?? 0) > 0};
  }
}

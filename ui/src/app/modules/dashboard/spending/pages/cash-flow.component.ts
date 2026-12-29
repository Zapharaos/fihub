import {NgTemplateOutlet} from '@angular/common';
import {Component, computed, DestroyRef, inject, OnInit, signal} from '@angular/core';
import {takeUntilDestroyed, toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {ActivatedRoute, Router, RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, forkJoin, of, Subject, switchMap} from 'rxjs';
import {MenuItem} from 'primeng/api';
import {Button} from 'primeng/button';
import {Message} from 'primeng/message';
import {Select} from 'primeng/select';
import {TableModule} from 'primeng/table';
import {Tab, TabList, TabPanel, TabPanels, Tabs} from 'primeng/tabs';
import {ModelsSpending, ModelsSpendingAnalysis, ModelsSpendingCategory, ModelsSpendingPayment, SpendingService} from '@core/api';
import {AllocationDonutComponent} from '@modules/dashboard/pages/overview/allocation-donut.component';
import {BarChartComponent} from '@shared/components/charts/bar-chart.component';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {RowMenuComponent} from '@shared/components/row-menu/row-menu.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors} from '@shared/utils/errors';
import {SpendingAnalysisComponent} from '../components/spending-analysis.component';
import {SpendingEvolutionComponent} from '../components/spending-evolution.component';
import {SpendingExportDialogComponent} from '../components/spending-export-dialog.component';
import {SpendingTilesComponent} from '../components/spending-tiles.component';
import {categoryOptions, elapsedMonths, figures, monthlyAverage, monthLabel, ROLLING, ROLLING_PERIOD, SERIES, yearLabel} from '../spending-utils';

const TABS = ['overview', 'analysis'];

const sumOf = (amounts: string[]) => amounts.reduce((total, a) => total + Number(a), 0);

/** Income and spending of a year, month by month: each month opens its detail, the total the one of the year. */
@Component({
  selector: 'app-cash-flow',
  imports: [NgTemplateOutlet, FormsModule, RouterLink, TranslatePipe, Button, Message, Select, TableModule, Tab, TabList, TabPanel, TabPanels, Tabs, AllocationDonutComponent, BarChartComponent, ListSkeletonComponent,
    RowMenuComponent, SpendingAnalysisComponent, SpendingEvolutionComponent, SpendingExportDialogComponent, SpendingTilesComponent, MoneyPipe],
  templateUrl: './cash-flow.component.html',
})
export class CashFlowComponent implements OnInit {
  private readonly spendingService = inject(SpendingService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly langChange = toSignal(this.translate.onLangChange);
  private readonly reload = new Subject<void>();

  private readonly currentYear = new Date().getFullYear();
  private readonly currentMonth = `${this.currentYear}-${String(new Date().getMonth() + 1).padStart(2, '0')}`;
  protected readonly tab = signal(TABS.find(t => t === this.route.snapshot.queryParamMap.get('tab')) ?? TABS[0]);
  /** Year (ROLLING: the last 12 months), found again when coming back from a month. */
  protected readonly year = signal(this.yearOf(this.route.snapshot.queryParamMap.get('year')));
  protected readonly rolling = computed(() => this.year() === ROLLING);
  private readonly elapsed = computed(() => this.rolling() ? 12 : elapsedMonths(this.year()));
  protected readonly firstYear = computed(() => Math.min(this.spending()?.first_year || this.currentYear, this.currentYear));
  protected readonly years = computed(() => {
    this.langChange();
    const first = Math.min(this.firstYear(), this.year() || this.currentYear);
    return [...Array.from({length: this.currentYear - first + 1}, (_, i) => ({value: this.currentYear - i, label: `${this.currentYear - i}`})),
      {value: ROLLING, label: this.translate.instant('spending.rolling') as string}];
  });
  /** Months of the year which started, as the API reads them. */
  private readonly period = computed(() => ({month: this.rolling() ? this.currentMonth : `${this.year()}-${String(this.elapsed()).padStart(2, '0')}`, months: this.elapsed()}));
  /** Address of the detail of the year. */
  protected readonly address = computed(() => this.rolling() ? ROLLING_PERIOD : `${this.year()}`);
  /** The whole year for the export, which leaves out the months to come. */
  protected readonly exportedMonth = computed(() => this.rolling() ? this.currentMonth : `${this.year()}-12`);

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly exportDialog = signal(false);
  /** The year, after the one before. */
  protected readonly spending = signal<ModelsSpending | undefined>(undefined);
  private readonly payments = signal<ModelsSpendingPayment[]>([]);
  private readonly categories = signal<ModelsSpendingCategory[]>([]);
  protected readonly analysis = signal<ModelsSpendingAnalysis | undefined>(undefined);

  protected readonly options = computed(() => {
    this.langChange();
    return categoryOptions(this.categories(), this.translate);
  });
  private readonly ofYear = (amounts?: string[]) => (amounts ?? []).slice(12, 12 + this.elapsed());
  protected readonly current = computed(() => figures(this.spending(), amounts => sumOf(this.ofYear(amounts))));
  /** The year before, over the same months. */
  protected readonly references = computed(() => {
    this.langChange();
    return [{label: this.rolling() ? this.translate.instant('spending.previous-rolling') as string : yearLabel(this.year() - 1, this.elapsed(), this.lang()),
      figures: figures(this.spending(), amounts => sumOf(amounts.slice(0, this.elapsed())))}];
  });
  /** One row per month, the latest first. */
  protected readonly rows = computed(() => {
    this.langChange();
    const s = this.spending();
    const checks = new Map((s?.checks ?? []).map(c => [c.month, c]));
    const uncategorized = new Map<string, number>();
    for (const p of this.payments().filter(p => p.counted && !p.category_id)) {
      const month = (p.date ?? '').slice(0, 7);
      uncategorized.set(month, (uncategorized.get(month) ?? 0) + 1);
    }
    return this.ofYear(s?.months).map((month, i) => {
      const at = (amounts?: string[]) => this.ofYear(amounts)[i] ?? '0';
      const check = checks.get(month);
      return {month, label: monthLabel(month, this.lang(), this.rolling() ? {month: 'long', year: 'numeric'} : {month: 'long'}),
        ...this.row(Number(at(s?.income)), Number(at(s?.totals)), Number(at(s?.invested))),
        state: check ? check.changed ? 'changed' : 'done' : month === this.currentMonth ? 'current' : 'none', uncategorized: uncategorized.get(month)};
    }).reverse();
  });
  protected readonly total = computed(() => {
    const now = this.current();
    return this.row(now?.income ?? 0, now?.spending ?? 0, now?.invested ?? 0);
  });
  /** Per month, since the first one with any spending. */
  protected readonly average = computed(() => {
    const s = this.spending();
    const of = (amounts?: string[]) => monthlyAverage(this.ofYear(amounts), this.ofYear(s?.totals));
    const spending = of(s?.totals);
    return spending === undefined ? undefined : this.row(of(s?.income) ?? 0, spending, of(s?.invested) ?? 0);
  });
  protected readonly checked = computed(() => this.rows().filter(r => r.state === 'done').length);

  /** Income and spending of each month, side by side. */
  protected readonly colors = [SERIES[1], SERIES[0]];
  protected readonly legends = computed(() => {
    this.langChange();
    return ['income', 'spending'].map(key => this.translate.instant(`spending.tile.${key}`) as string);
  });
  protected readonly bars = computed(() => this.rows().map(r => ({label: r.month, parts: [Number(r.income), Number(r.spending)]})).reverse());
  /** Share of each category in the spending of the year. */
  protected readonly distribution = computed(() => {
    const options = new Map(this.options().map(o => [o.id, o.label]));
    const items = [...this.current()?.categories ?? []].filter(([, amount]) => amount > 0).sort((a, b) => b[1] - a[1]);
    const total = items.reduce((sum, [, amount]) => sum + amount, 0);
    return {total: total.toFixed(2), items: items.map(([id, amount]) => ({id, label: options.get(id) ?? this.translate.instant('spending.uncategorized') as string,
      value: amount.toFixed(2), weight: `${amount * 100 / total}`}))};
  });
  /** Menu of the header. */
  protected readonly actions = computed<MenuItem[]>(() => {
    this.langChange();
    const item = (key: string, icon: string, command: () => void) => ({label: this.translate.instant(`spending.${key}`) as string, icon: `pi ${icon}`, command});
    return [
      ...this.checked() < this.rows().length ? [item('check.mark-year', 'pi-check', () => this.checkAll())] : [],
      item('export', 'pi-download', () => this.exportDialog.set(true)),
    ];
  });

  ngOnInit(): void {
    this.reload.pipe(
      switchMap(() => forkJoin({
        spending: this.spendingService.getSpending(this.exportedMonth(), 24),
        categories: this.spendingService.listSpendingCategories(),
        // the rest of the page does without them
        payments: this.spendingService.listSpendingPayments(this.period().month, this.period().months).pipe(catchError(() => of([]))),
        analysis: this.spendingService.getSpendingAnalysis().pipe(catchError(() => of(undefined))),
      }).pipe(catchError(() => of(undefined)))),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(r => {
      this.failed.set(!r);
      this.loading.set(false);
      if (r) {
        this.spending.set(r.spending);
        this.categories.set(r.categories);
        this.payments.set(r.payments);
        this.analysis.set(r.analysis);
      }
    });
    this.load();
  }

  protected load(): void {
    this.loading.set(true);
    this.reload.next();
  }

  protected refresh(): void {
    this.reload.next();
  }

  protected onYear(year: number): void {
    this.year.set(year);
    this.setQuery({year: year === ROLLING ? ROLLING_PERIOD : year === this.currentYear ? null : year});
    this.load();
  }

  protected onTab(tab: string | number | undefined): void {
    this.tab.set(`${tab}`);
    this.setQuery({tab: tab === TABS[0] ? null : tab});
  }

  protected open(period: string): void {
    void this.router.navigate(['/dashboard/cash-flow', period]);
  }

  private checkAll(): void {
    this.spendingService.setSpendingChecks({...this.period(), checked: true}).subscribe({
      next: () => this.reload.next(),
      error: e => handleErrors(e, this.notificationService),
    });
  }

  protected lang(): string {
    return this.translate.getCurrentLang() ?? 'en';
  }

  private row(income: number, spending: number, invested: number) {
    return {income: income.toFixed(2), spending: spending.toFixed(2), saved: (income - spending).toFixed(2), invested: invested.toFixed(2),
      rate: income > 0 ? Math.round((income - spending) * 100 / income) : undefined};
  }

  private yearOf(text: string | null): number {
    const year = /^\d{4}$/.test(text ?? '') ? Number(text) : this.currentYear;
    return text === ROLLING_PERIOD ? ROLLING : Math.min(year, this.currentYear);
  }

  private setQuery(queryParams: Record<string, unknown>): void {
    void this.router.navigate([], {relativeTo: this.route, queryParams, queryParamsHandling: 'merge', replaceUrl: true});
  }
}

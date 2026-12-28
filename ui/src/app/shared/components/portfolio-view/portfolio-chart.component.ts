import {ChangeDetectionStrategy, Component, computed, inject, input, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {Button} from 'primeng/button';
import {SelectButton} from 'primeng/selectbutton';
import {Drawer} from 'primeng/drawer';
import {Badge} from 'primeng/badge';
import {ModelsPortfolioPerformance, ModelsPortfolioValueSeries, PortfolioService} from '@core/api';
import {PeriodSelectorComponent} from '@shared/components/period-selector/period-selector.component';
import {LineChartComponent} from '@shared/components/charts/line-chart.component';
import {StackedAreaChartComponent} from '@shared/components/charts/stacked-area-chart.component';
import {LineInput, num, StackInput} from '@shared/utils/portfolio-charts';
import {portfolioGroupLabel} from '@shared/utils/portfolio-groups';
import {PeriodSelection, PORTFOLIO_PERIODS, PortfolioPeriod, signClass} from '@shared/utils/portfolio';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {PercentValuePipe} from '@shared/pipes/percent-value.pipe';
import {
  CHART_GRANULARITIES,
  ChartGranularity,
  ChartMetric,
  ChartPeriod,
  chartRange,
  ChartType,
  resolveGranularity,
} from '@modules/dashboard/scope/utils/scope-chart';
import {EMPTY_VIEW_FILTER, filterCount, ViewAccount, ViewFilter, ViewQuery, viewScope} from './view-filter';
import {ViewFiltersComponent} from './view-filters.component';

export type CompareKind = 'account' | 'broker' | 'asset';
/** Split of the chart: the whole scope, or one line (or stacked layer) per element. */
export type Breakdown = 'total' | CompareKind;
/** Periods kept in the chart bar; the others are in the side panel. */
const QUICK_PERIODS: PortfolioPeriod[] = ['1M', 'YTD', '1Y', 'ALL'];
type FilterKind = 'accounts' | 'brokers' | 'assets';

/**
 * Value / performance chart of a portfolio scope. The metric and a few periods are at hand; the other periods, the
 * chart type, the split (per account, broker or asset), the granularity and the elements left out of the view are in
 * a side panel. Split: one line per element, stacked in the area view (performance: gain over the invested amount).
 * The chart only: the page tables do not follow it.
 */
@Component({
  selector: 'app-portfolio-chart',
  imports: [FormsModule, TranslatePipe, Button, SelectButton, Drawer, Badge, PeriodSelectorComponent, LineChartComponent,
    StackedAreaChartComponent, ViewFiltersComponent, MoneyPipe, PercentValuePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <section class="section-card p-5 flex flex-col gap-4 transition-opacity" [class.opacity-60]="loading() && dates().length > 1" [attr.aria-busy]="loading()">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-3">
          <h2 class="section-title">{{ title() | translate }}</h2>
          <p-selectbutton size="small" [options]="metricOptions" optionValue="v" [allowEmpty]="false" [ngModel]="metric()" (ngModelChange)="setMetric($event)"
                          [ariaLabel]="'scope.chart.metric.label' | translate">
            <ng-template #item let-o>{{ o.l | translate }}</ng-template>
          </p-selectbutton>
          @if (loading()) { <i class="pi pi-spin pi-spinner text-xs text-surface-400"></i> }
        </div>
        <div class="flex md:flex-wrap items-center gap-2 max-md:w-full">
          <app-period-selector class="max-md:grow" [(period)]="period" [(customRange)]="customRange" [periods]="quickPeriods()" [allowCustom]="period === 'CUSTOM'" (changed)="reload()" />
          <span class="relative inline-flex">
            <p-button size="small" severity="secondary" [outlined]="true" icon="pi pi-sliders-h" styleClass="phone-icon-only" [label]="'view.options' | translate" (click)="drawer = true" />
            @if (filtered()) { <p-badge [value]="filtered()" severity="contrast" class="absolute -top-2 -right-2" /> }
          </span>
        </div>
      </div>

      @if (query().empty) {
        <div class="h-48 flex items-center justify-center text-sm text-surface-500">{{ 'view.filters.everything-excluded' | translate }}</div>
      } @else if (metric() === 'value') {
        @if (dates().length < 2) {
          <div class="h-48 flex items-center justify-center text-sm text-surface-500">{{ loading() ? '' : ('dashboard.value.empty' | translate) }}</div>
        } @else if (chartType() === 'area' && split()) {
          <app-stacked-area-chart [otherLabel]="'dashboard.allocation.other' | translate" [series]="stackSeries()" [locale]="locale" [currency]="currency()"
                                  [granularity]="usedGranularity()" [ariaLabel]="title() | translate" />
        } @else {
          <app-line-chart [dates]="dates()" [lines]="valueLines()" [area]="chartType() === 'area'" [locale]="locale" [currency]="currency()"
                          [granularity]="usedGranularity()" [ariaLabel]="title() | translate" />
        }
      } @else {
        @if (dates().length < 2) {
          <div class="h-48 flex items-center justify-center text-sm text-surface-500">{{ loading() ? '' : ('dashboard.value.empty' | translate) }}</div>
        } @else {
          @if (!split() && performance(); as p) {
            <dl class="grid grid-cols-2 sm:grid-cols-4 gap-3 m-0">
              <div class="detail-item"><dt>TWR</dt><dd class="font-semibold" [class]="signClass(p.twr)">{{ p.twr | pct: 'ratio' }}</dd></div>
              <div class="detail-item"><dt>XIRR</dt><dd class="font-semibold" [class]="signClass(p.xirr)">{{ p.xirr | pct: 'ratio' }}</dd></div>
              <div class="detail-item"><dt>{{ 'dashboard.performance.gain' | translate }}</dt><dd class="font-semibold" [class]="signClass(p.gain)">{{ p.gain | money: currency() }}</dd></div>
              <div class="detail-item"><dt>{{ 'dashboard.performance.net-flows' | translate }}</dt><dd class="font-semibold">{{ p.net_flows | money: currency() }}</dd></div>
            </dl>
          }
          @if (split()) { <p class="text-xs text-surface-500 m-0">{{ 'view.compare.performance-hint' | translate }}</p> }
          <app-line-chart [dates]="dates()" [lines]="perfLines()" format="percent" [includeZero]="true" [area]="chartType() === 'area' && !split()" [locale]="locale"
                          [granularity]="usedGranularity()" [ariaLabel]="title() | translate" />
        }
      }
    </section>

    <p-drawer [(visible)]="drawer" position="right" appendTo="body" styleClass="!w-[24rem] !max-w-full" [header]="'view.options' | translate">
      <div class="flex flex-col gap-5">
        <section class="flex flex-col gap-1.5">
          <span class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'dashboard.period.label' | translate }}</span>
          <app-period-selector [(period)]="period" [(customRange)]="customRange" [periods]="otherPeriods" [allowCustom]="true" (changed)="reload()" />
        </section>
        @if (breakdowns().length > 1) {
          <section class="flex flex-col gap-1.5">
            <span class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'view.breakdown.label' | translate }}</span>
            <p-selectbutton size="small" [options]="breakdowns()" [allowEmpty]="false" [ngModel]="breakdown()" (ngModelChange)="setBreakdown($event)"
                            [ariaLabel]="'view.breakdown.label' | translate">
              <ng-template #item let-b>{{ ('view.breakdown.' + b) | translate }}</ng-template>
            </p-selectbutton>
          </section>
        }
        <section class="flex flex-col gap-1.5">
          <span class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'scope.chart.type.label' | translate }}</span>
          <p-selectbutton size="small" [options]="chartTypeOptions" optionValue="v" [allowEmpty]="false"
                          [ngModel]="chartType()" (ngModelChange)="setChartType($event)" [ariaLabel]="'scope.chart.type.label' | translate">
            <ng-template #item let-o><i class="pi {{ o.i }} !text-xs mr-1.5"></i>{{ ('scope.chart.type.' + o.v) | translate }}</ng-template>
          </p-selectbutton>
          @if (split() && chartType() === 'area' && metric() === 'value') {
            <span class="text-xs text-surface-500">{{ 'view.breakdown.stacked-hint' | translate }}</span>
          }
        </section>
        <section class="flex flex-col gap-1.5">
          <span class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'scope.chart.granularity.label' | translate }}</span>
          <p-selectbutton size="small" [options]="granularityOptions" optionValue="value" [allowEmpty]="false" [ngModel]="granularity()"
                          (ngModelChange)="granularity.set($event); reload()" [ariaLabel]="'scope.chart.granularity.label' | translate">
            <ng-template #item let-o>{{ o.label | translate }}</ng-template>
          </p-selectbutton>
        </section>
        <h3 class="text-sm font-semibold m-0">{{ 'view.filters.title' | translate }}</h3>
        <app-view-filters [accountIds]="accountIds()" [brokerIds]="brokerIds()" [kinds]="filterKinds()" [filter]="filter()"
                          (filterChange)="setFilter($event)" (accounts)="onAccounts($event)" />
      </div>
    </p-drawer>
  `,
})
export class PortfolioChartComponent implements OnInit {
  private readonly portfolioService = inject(PortfolioService);
  private readonly translate = inject(TranslateService);

  /** Scope of the page (undefined: every account). */
  readonly accountIds = input<string[] | undefined>(undefined);
  readonly brokerIds = input<string[] | undefined>(undefined);
  /** Splits offered in the side panel; the first one is the default. */
  readonly breakdowns = input<Breakdown[]>(['total']);
  readonly filterKinds = input<FilterKind[]>(['accounts', 'brokers', 'assets']);
  readonly initialPeriod = input<ChartPeriod>('1Y');

  protected readonly signClass = signClass;
  protected readonly locale = this.translate.getCurrentLang() ?? 'en';
  protected readonly metricOptions = [{v: 'value', l: 'scope.chart.metric.value'}, {v: 'performance', l: 'scope.chart.metric.performance'}];
  protected readonly chartTypeOptions = [{v: 'line', i: 'pi-chart-line'}, {v: 'area', i: 'pi-wave-pulse'}];
  /** Periods of the side panel: those not in the bar. */
  protected readonly otherPeriods = PORTFOLIO_PERIODS.filter(p => !QUICK_PERIODS.includes(p));
  protected readonly granularityOptions = CHART_GRANULARITIES.map(value => ({value, label: `scope.chart.granularity.${value}`}));

  protected period: ChartPeriod = '1Y';
  protected customRange: Date[] | null = null;
  protected drawer = false;
  protected readonly metric = signal<ChartMetric>('value');
  protected readonly chartType = signal<ChartType>('area');
  protected readonly breakdown = signal<Breakdown>('total');
  /** Split per element (null: the whole scope). */
  protected readonly split = computed<CompareKind | null>(() => this.breakdown() === 'total' ? null : this.breakdown() as CompareKind);
  protected readonly granularity = signal<ChartGranularity>('auto');
  protected readonly filter = signal<ViewFilter>(EMPTY_VIEW_FILTER);
  protected readonly filtered = computed(() => filterCount(this.filter()));
  private readonly scopeAccounts = signal<ViewAccount[]>([]);
  protected readonly query = signal<ViewQuery>({empty: false});

  protected readonly loading = signal(false);
  protected readonly usedGranularity = signal<'day' | 'week' | 'month'>('day');
  protected readonly series = signal<ModelsPortfolioValueSeries | undefined>(undefined);
  protected readonly performance = signal<ModelsPortfolioPerformance | undefined>(undefined);
  protected readonly currency = signal<string | undefined>(undefined);

  protected readonly title = computed(() => this.split()
    ? 'view.compare.title-' + this.split()
    : (this.metric() === 'value' ? 'scope.chart.title-value' : 'scope.chart.title-performance'));
  protected readonly dates = computed(() => this.metric() === 'performance' && !this.split()
    ? (this.performance()?.points ?? []).map(p => p.date ?? '')
    : (this.series()?.series?.[0]?.points ?? []).map(p => p.date ?? ''));
  private readonly labelled = computed(() => {
    const group = this.series()?.group_by ?? 'total';
    return (this.series()?.series ?? []).map(s => ({
      // asset: its symbol only ("SYM · Name" is too long for the legend); accounts and brokers carry their name
      ...s, label: group === 'asset' ? (s.label ?? '').split(' · ')[0]
        : group === 'account' || group === 'broker' ? s.label ?? ''
          : portfolioGroupLabel(group, s.key, s.label, k => this.translate.instant(k), this.locale),
    }));
  });
  protected readonly valueLines = computed<LineInput[]>(() => {
    const s = this.series()?.series ?? [];
    if (this.split()) {
      return this.labelled().map(serie => ({key: serie.key ?? '', label: serie.label, values: (serie.points ?? []).map(p => num(p.value))}));
    }
    if (!s.length) return [];
    const totals = this.dates().map((_, i) => s.reduce((sum, serie) => sum + num(serie.points?.[i]?.value), 0));
    const invested = this.dates().map((_, i) => s.reduce((sum, serie) => sum + num(serie.points?.[i]?.net_invested), 0));
    return [
      {key: 'value', label: this.translate.instant('scope.chart.value'), values: totals},
      {key: 'invested', label: this.translate.instant('scope.chart.invested'), values: invested, dashed: true, color: '#94a3b8'},
      // gain = value − net invested (interest, dividends and price moves)
      {key: 'gain', label: this.translate.instant('scope.chart.gain'), values: totals.map((v, i) => v - invested[i]), color: '#22c55e'},
    ];
  });
  protected readonly stackSeries = computed<StackInput[]>(() => this.labelled().map(s => ({key: s.key ?? '', label: s.label, points: s.points ?? []})));
  protected readonly perfLines = computed<LineInput[]>(() => {
    if (this.split()) {
      // gain over the invested amount of each element (no TWR per element)
      return this.labelled().map(serie => ({
        key: serie.key ?? '', label: serie.label,
        values: (serie.points ?? []).map(p => num(p.net_invested) > 0 ? (num(p.value) - num(p.net_invested)) / num(p.net_invested) : null),
      }));
    }
    return [{key: 'twr', label: 'TWR', values: (this.performance()?.points ?? []).map(p => num(p.twr))}];
  });

  ngOnInit(): void {
    this.period = this.initialPeriod();
    this.breakdown.set(this.breakdowns()[0]);
    this.reload();
  }

  /** Periods of the bar, plus the selected one when it comes from the side panel. */
  protected quickPeriods(): PortfolioPeriod[] {
    const p: PeriodSelection = this.period;
    return PORTFOLIO_PERIODS.filter(x => x === p || QUICK_PERIODS.includes(x));
  }

  protected setMetric(metric: ChartMetric): void {
    this.metric.set(metric);
    this.loadChart();
  }

  protected setBreakdown(breakdown: Breakdown): void {
    this.breakdown.set(breakdown);
    this.loadChart();
  }

  protected setChartType(type: ChartType): void {
    this.chartType.set(type);
    this.loadChart();
  }

  protected setFilter(filter: ViewFilter): void {
    this.filter.set(filter);
    this.reload();
  }

  protected onAccounts(accounts: ViewAccount[]): void {
    this.scopeAccounts.set(accounts);
    if (this.filtered()) {
      this.reload();
    }
  }

  /** Period or filters changed. */
  protected reload(): void {
    const range = chartRange(this.period, this.customRange);
    const scope = viewScope(this.scopeAccounts(), this.accountIds(), this.brokerIds(), this.filter());
    this.query.set({...scope, from: range.from, to: range.to});
    this.loadChart();
  }

  private loadChart(): void {
    const q = this.query();
    if (q.empty) {
      this.series.set(undefined);
      this.performance.set(undefined);
      return;
    }
    const range = {from: q.from, to: q.to};
    const granularity = resolveGranularity(this.granularity(), range);
    this.usedGranularity.set(granularity);
    this.loading.set(true);
    if (this.metric() === 'performance' && !this.split()) {
      const custom = this.period === 'CUSTOM';
      this.portfolioService.getPortfolioPerformance(q.accountIds, q.brokerIds, this.period, custom ? q.from : undefined, custom ? q.to : undefined,
        undefined, granularity, q.excludeAssetIds).subscribe({
        next: p => {
          this.performance.set(p);
          this.currency.set(p.base_currency);
          this.loading.set(false);
        },
        error: () => {
          this.performance.set(undefined);
          this.loading.set(false);
        },
      });
      return;
    }
    const group = this.breakdown();
    this.portfolioService.getPortfolioSeries(q.accountIds, q.brokerIds, q.from, q.to, group, granularity, q.excludeAssetIds).subscribe({
      next: s => {
        this.series.set(s);
        this.currency.set(s.base_currency);
        this.loading.set(false);
      },
      error: () => {
        this.series.set(undefined);
        this.loading.set(false);
      },
    });
  }
}

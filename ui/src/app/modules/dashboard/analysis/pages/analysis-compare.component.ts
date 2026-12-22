import {Component, computed, DestroyRef, inject, OnInit, signal} from '@angular/core';
import {takeUntilDestroyed} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {ActivatedRoute, Router} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {Button} from 'primeng/button';
import {Message} from 'primeng/message';
import {Select} from 'primeng/select';
import {SelectButton} from 'primeng/selectbutton';
import {catchError, combineLatest, distinctUntilChanged, forkJoin, map, Observable, of, startWith, Subject, switchMap, tap} from 'rxjs';
import {AssetsService, ModelsAsset, PortfolioService} from '@core/api';
import {AssetSelectComponent} from '@shared/components/asset-select/asset-select.component';
import {LineChartComponent} from '@shared/components/charts/line-chart.component';
import {InfoHintComponent} from '@shared/components/info-hint/info-hint.component';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {MONEY_DECIMALS} from '@shared/pipes/money.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {AssetAliasService} from '@shared/services/asset-alias.service';
import {PrivacyService} from '@shared/services/privacy.service';
import {toIsoDay} from '@shared/utils/date';
import {formatDecimal} from '@shared/utils/decimal';
import {formatPercent} from '@shared/utils/portfolio';
import {LineInput} from '@shared/utils/portfolio-charts';
import {AnalysisApiService, analysisErrorKey, AnalysisPeriod, CompareReport, CompareSide} from '../analysis-api.service';
import {CompareFormat, compareGroups, correlationLevel, thin} from '../compare-utils';
import {ANALYSIS_PERIODS} from './analysis-positions.component';

interface CompareOption {
  /** `asset:<id>`, `account:<id>` or `broker:<id>` */
  ref: string;
  name: string;
  detail: string;
}

interface CompareOptionGroup {
  label: string;
  items: CompareOption[];
}

/** History requested for the whole period (same bound as the backend for two assets which are not held). */
const MAX_YEARS = 10;

/** Compares two accounts or brokers of the user, or assets (held or not); the selection lives in the URL (a, b, period). */
@Component({
  selector: 'app-analysis-compare',
  imports: [FormsModule, TranslatePipe, Button, Message, Select, SelectButton, AssetSelectComponent, InfoHintComponent, LineChartComponent,
    ListSkeletonComponent, UtcDatePipe],
  templateUrl: './analysis-compare.component.html',
})
export class AnalysisCompareComponent implements OnInit {
  private readonly api = inject(AnalysisApiService);
  private readonly portfolio = inject(PortfolioService);
  private readonly assets = inject(AssetsService);
  protected readonly aliases = inject(AssetAliasService);
  private readonly translate = inject(TranslateService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly privacy = inject(PrivacyService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly reload = new Subject<void>();

  protected readonly sides = ['a', 'b'] as const;
  protected readonly periods = ANALYSIS_PERIODS.map(p => ({value: p, label: `analysis.periods.${p}`}));
  protected readonly period = signal<AnalysisPeriod>('1Y');
  protected readonly refs = signal<{a: string | null; b: string | null}>({a: null, b: null});
  protected readonly loading = signal(false);
  protected readonly errorKey = signal<string | null>(null);
  /** Symbols whose prices are being downloaded ('': none). */
  protected readonly downloading = signal('');
  /** Sides showing the search of an asset which is not held. */
  protected readonly searching = signal({a: false, b: false});
  protected readonly data = signal<CompareReport | null>(null);
  private readonly groups = signal<CompareOptionGroup[]>([]);
  private readonly others = signal<CompareOption[]>([]);
  private optionsLoaded = false;

  /** Options of each side, without the element chosen on the other one. */
  protected readonly options = computed(() => {
    const without = (ref: string | null) => [...this.groups(), {label: 'analysis.compare.groups.others', items: this.others()}]
      .map(g => ({...g, items: g.items.filter(i => i.ref !== ref)}))
      .filter(g => g.items.length > 0);
    return {a: without(this.refs().b), b: without(this.refs().a)};
  });
  protected readonly rows = computed(() => {
    const d = this.data();
    return d ? compareGroups(d) : [];
  });
  /** Names of the compared assets which are not held. */
  protected readonly notHeld = computed(() => {
    const d = this.data();
    return d ? [d.a, d.b].filter(s => !s.held).map(s => this.label(s)).join(', ') : '';
  });
  protected readonly correlation = computed(() => correlationLevel(this.data()?.correlation ?? null));
  private readonly points = computed(() => thin(this.data()?.points ?? []));
  protected readonly dates = computed(() => this.points().map(p => p.date));
  /** Growth since the first shared day (the API indices are in base 100). */
  protected readonly lines = computed<LineInput[]>(() => {
    const d = this.data();
    return d ? this.sides.map(s => ({key: s, label: this.label(d[s]), values: this.points().map(p => p[s] / 100 - 1)})) : [];
  });

  protected get locale(): string {
    return this.translate.getCurrentLang() || 'en';
  }

  ngOnInit(): void {
    const selection$ = this.route.queryParamMap.pipe(
      map(q => ({a: q.get('a'), b: q.get('b'), period: ANALYSIS_PERIODS.find(p => p === q.get('period')) ?? '1Y'})),
      distinctUntilChanged((x, y) => x.a === y.a && x.b === y.b && x.period === y.period),
      tap(({a, b, period}) => {
        this.refs.set({a, b});
        this.period.set(period);
        this.searching.set({a: false, b: false});
      }),
    );
    combineLatest([selection$, this.reload.pipe(startWith(undefined))]).pipe(
      tap(([{a, b}]) => {
        this.errorKey.set(null);
        this.downloading.set('');
        this.loading.set(!!a && !!b);
      }),
      switchMap(([{a, b, period}]) => this.loadOptions().pipe(
        switchMap(() => this.loadOthers([a, b])),
        switchMap(others => a && b ? this.downloadPrices(others, period).pipe(switchMap(() => this.api.compare(a, b, period))) : of(null)),
        catchError(e => {
          this.errorKey.set(analysisErrorKey(e, 'analysis.error'));
          return of(null);
        }),
      )),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(d => {
      this.data.set(d);
      this.loading.set(false);
    });
  }

  /** Displays a metric, or the signed difference of two (percentages: in points). */
  protected value(v: number | null, format: CompareFormat, difference = false): string {
    if (v === null) {
      return '—';
    }
    if (format === 'money' && this.privacy.hideAmounts()) {
      return this.privacy.mask;
    }
    const sign = difference && v > 0 ? '+' : '';
    switch (format) {
      case 'percent':
        return sign + (difference ? `${this.number(v * 100, 0, 2)} pts` : formatPercent(v, this.locale, 'ratio'));
      case 'money':
        return sign + formatDecimal(String(v), this.locale, this.data()?.base_currency, undefined, MONEY_DECIMALS);
      case 'count':
        return sign + this.number(v, 0, 0);
      default:
        return sign + this.number(v, 2, 2);
    }
  }

  protected number(v: number, minimumFractionDigits: number, maximumFractionDigits: number): string {
    return new Intl.NumberFormat(this.locale, {minimumFractionDigits, maximumFractionDigits}).format(v);
  }

  protected label(side: CompareSide): string {
    return side.symbol || side.name;
  }

  protected subtitle(side: CompareSide): string {
    if (!side.held) {
      return `${this.aliases.name(side.id, side.name)} · ${this.translate.instant('analysis.compare.not-held')}`;
    }
    return side.kind === 'asset' ? this.aliases.name(side.id, side.name) : this.translate.instant(`analysis.compare.kinds.${side.kind}`);
  }

  protected select(params: {a?: string | null; b?: string | null; period?: AnalysisPeriod}): void {
    this.router.navigate([], {relativeTo: this.route, queryParams: params, queryParamsHandling: 'merge'});
  }

  protected swap(): void {
    const {a, b} = this.refs();
    this.select({a: b, b: a});
  }

  protected retry(): void {
    this.reload.next();
  }

  protected toggleSearch(side: 'a' | 'b'): void {
    this.searching.update(v => ({...v, [side]: !v[side]}));
  }

  protected selectAsset(side: 'a' | 'b', asset: ModelsAsset | null): void {
    if (asset?.id) {
      this.select({[side]: `asset:${asset.id}`});
      // the same asset again: the URL does not change
      this.searching.update(v => ({...v, [side]: false}));
    }
  }

  /** Elements of the portfolio (once). */
  private loadOptions(): Observable<unknown> {
    if (this.optionsLoaded) {
      return of(undefined);
    }
    return forkJoin({
      positions: this.portfolio.getPortfolioPositions(),
      accounts: this.portfolio.getPortfolioAccountSummaries(),
      brokers: this.portfolio.getPortfolioBrokerSummaries(),
    }).pipe(tap(({positions, accounts, brokers}) => {
      this.groups.set([
        {
          label: 'analysis.compare.groups.assets',
          items: (positions.positions ?? []).map(p => ({ref: `asset:${p.asset_id}`, name: p.symbol ?? '', detail: this.aliases.name(p.asset_id, p.name)})),
        },
        {
          label: 'analysis.compare.groups.accounts',
          items: (accounts.items ?? []).map(a => ({ref: `account:${a.id}`, name: a.name ?? '', detail: a.broker_name ?? ''})),
        },
        {
          label: 'analysis.compare.groups.brokers',
          items: (brokers.items ?? []).map(b => ({ref: `broker:${b.id}`, name: b.name ?? '', detail: ''})),
        },
      ]);
      this.optionsLoaded = true;
    }));
  }

  /** Selected assets out of the open positions, named and added to the options. */
  private loadOthers(refs: (string | null)[]): Observable<CompareOption[]> {
    const held = this.groups().flatMap(g => g.items.map(i => i.ref));
    const requests = refs.filter((ref): ref is string => !!ref?.startsWith('asset:') && !held.includes(ref)).map(ref => {
      const known = this.others().find(o => o.ref === ref);
      return known ? of(known) : this.assets.getAsset(ref.slice('asset:'.length)).pipe(
        map((a): CompareOption => ({ref, name: a.symbol ?? '', detail: this.aliases.name(a.id, a.name)})),
        tap(o => this.others.update(list => [...list, o])),
        // unknown asset: the comparison answers with its own error
        catchError(() => of(null)),
      );
    });
    return requests.length ? forkJoin(requests).pipe(map(list => list.filter(o => o !== null))) : of([]);
  }

  /** Reading the price history makes the backend download the missing days from the provider. */
  private downloadPrices(others: CompareOption[], period: AnalysisPeriod): Observable<unknown> {
    if (!others.length) {
      return of(undefined);
    }
    this.downloading.set(others.map(o => o.name).join(', '));
    const start = new Date();
    start.setFullYear(start.getFullYear() - (period === 'ALL' ? MAX_YEARS : 1));
    // the period ends on the last valuation of the portfolio, which can precede today
    start.setDate(start.getDate() - 31);
    return forkJoin(others.map(o => this.assets.getAssetPrices(o.ref.slice('asset:'.length), toIsoDay(start)).pipe(
      // provider unavailable: compare with the prices already known
      catchError(() => of([])),
    ))).pipe(tap(() => this.downloading.set('')));
  }
}

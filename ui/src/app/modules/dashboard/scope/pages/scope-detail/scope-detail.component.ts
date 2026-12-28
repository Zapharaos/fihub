import {isCashMovement, transactionTitle} from '@shared/utils/transaction-types';
import {UncategorizedLinkComponent} from '@modules/dashboard/spending/components/uncategorized-link.component';
import {BackLinkDirective} from "@shared/directives/back-link.directive";
import {Component, computed, DestroyRef, ElementRef, inject, OnInit, signal, viewChild} from '@angular/core';
import {takeUntilDestroyed} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {ActivatedRoute, Router, RouterLink} from '@angular/router';
import {catchError, forkJoin, map, Observable, of, switchMap} from 'rxjs';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {Button} from 'primeng/button';
import {SelectButton} from 'primeng/selectbutton';
import {Skeleton} from 'primeng/skeleton';
import {Tag} from 'primeng/tag';
import {ToggleSwitch} from 'primeng/toggleswitch';
import {TableModule} from 'primeng/table';
import {Tabs, TabList, Tab, TabPanels, TabPanel} from 'primeng/tabs';
import {
  AccountsService,
  BrokerService,
  ModelsAccount,
  ModelsPortfolioPositions,
  ModelsPortfolioSummary,
  ModelsSyncRun,
  ModelsSyncSettings,
  ModelsTransaction,
  PortfolioService,
  SyncService,
  TransactionsService,
} from '@core/api';
import {AccountWithImage, BrokerImageService, BrokerWithImage} from '@shared/services/broker-image.service';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors} from '@shared/utils/errors';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {DecimalAmountPipe} from '@shared/pipes/decimal-amount.pipe';
import {PercentValuePipe} from '@shared/pipes/percent-value.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {EntityAvatarComponent} from '@shared/components/entity-avatar/entity-avatar.component';
import {signClass} from '@shared/utils/portfolio';
import {accountHasPositions, accountTypeLabel} from '@shared/utils/accounts';
import {transactionTypeLabel, transactionTypeSeverity} from '@shared/utils/transaction-types';
import {SyncRunsTableComponent} from '@modules/dashboard/sync/components/sync-runs-table.component';
import {SyncStatusTagComponent} from '@modules/dashboard/sync/components/sync-status-tag.component';
import {formatDuration, SYNC_RUNS_PAGE_SIZE} from '@modules/dashboard/sync/utils/sync-runs';


import {PortfolioChartComponent} from '@shared/components/portfolio-view/portfolio-chart.component';
import {AssetNamePipe} from "@shared/pipes/asset-name.pipe";
import {InfoHintComponent} from "@shared/components/info-hint/info-hint.component";
import {TransactionTypeComponent} from "@shared/components/transaction-type/transaction-type.component";
import {AccountActionsComponent} from "@modules/dashboard/accounts/components/account-actions/account-actions.component";
import {BrokerDetailsDialogComponent} from "@modules/dashboard/brokers/components/broker-details-dialog/broker-details-dialog.component";
export type ScopeKind = 'account' | 'broker';

import {TransactionExportDialogComponent} from "@modules/dashboard/transactions/components/export-dialog/export-dialog.component";

/** Detail of an account or a broker: KPIs, value / performance chart, positions, recent transactions, sync (accounts). */
@Component({
  selector: 'app-scope-detail',
  imports: [ToggleSwitch, TransactionExportDialogComponent, TransactionTypeComponent, InfoHintComponent, AssetNamePipe, BackLinkDirective, 
    FormsModule, RouterLink, TranslatePipe, Button, SelectButton, Skeleton, PercentValuePipe, PortfolioChartComponent, Tag, TableModule,
    Tabs, TabList, Tab, TabPanels, TabPanel, MoneyPipe, DecimalAmountPipe, UtcDatePipe,
    EntityAvatarComponent, SyncRunsTableComponent, SyncStatusTagComponent, AccountActionsComponent, BrokerDetailsDialogComponent, UncategorizedLinkComponent,
  ],
  templateUrl: './scope-detail.component.html',
})
export class ScopeDetailComponent implements OnInit {
  protected readonly isCashMovement = isCashMovement;
  /** Nothing with a quantity to show: no column for it. */
  protected readonly allCash = (transactions?: ModelsTransaction[]) => !!transactions?.every(isCashMovement);
  protected readonly transactionTitle = transactionTitle;
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly portfolioService = inject(PortfolioService);
  private readonly transactionsService = inject(TransactionsService);
  private readonly accountsService = inject(AccountsService);
  private readonly brokerService = inject(BrokerService);
  private readonly syncService = inject(SyncService);
  private readonly brokerImageService = inject(BrokerImageService);
  private readonly notificationService = inject(NotificationService);
  private readonly translateService = inject(TranslateService);

  protected readonly signClass = signClass;
  protected readonly accountTypeLabel = accountTypeLabel;
  protected readonly typeLabel = transactionTypeLabel;
  protected readonly typeSeverity = transactionTypeSeverity;
  protected readonly duration = formatDuration;
  protected readonly locale = this.translateService.getCurrentLang() ?? 'en';
  protected readonly today = new Date();

  protected kind: ScopeKind = 'account';
  protected id = '';
  protected exportVisible = false;
  /** Broker page: details dialog, opened at once by ?edit=1 (link of the tax page). */
  protected detailsVisible = false;

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly summary = signal<ModelsPortfolioSummary | undefined>(undefined);
  protected readonly baseCurrency = signal<string | undefined>(undefined);
  protected readonly account = signal<ModelsAccount | undefined>(undefined);
  protected readonly broker = signal<BrokerWithImage | undefined>(undefined);
  /** Broker page: its accounts summaries. */
  protected readonly accounts = signal<ModelsPortfolioSummary[]>([]);

  // Tabs
  protected readonly positions = signal<ModelsPortfolioPositions | undefined>(undefined);
  protected readonly positionsLoading = signal(true);
  protected readonly transactions = signal<ModelsTransaction[]>([]);
  protected readonly transactionsTotal = signal(0);
  protected readonly transactionsLoading = signal(true);
  protected readonly syncSettings = signal<ModelsSyncSettings | undefined>(undefined);
  protected readonly runs = signal<ModelsSyncRun[]>([]);
  protected readonly runsTotal = signal(0);
  protected readonly runsLoading = signal(false);
  protected runsPage = 1;
  protected runsPageSize = SYNC_RUNS_PAGE_SIZE;
  protected tab = 'positions';
  /** Broker page: ids of its archived (closed) accounts, hidden unless showArchived. */
  protected readonly archivedIds = signal<Set<string>>(new Set());
  protected readonly showArchivedSig = signal(false);
  get showArchived(): boolean { return this.showArchivedSig(); }
  set showArchived(v: boolean) { this.showArchivedSig.set(v); }
  protected readonly archivedCount = computed(() => this.accounts().filter(a => this.archivedIds().has(a.id ?? '')).length);
  protected readonly visibleAccounts = computed(() => this.showArchivedSig()
    ? this.accounts() : this.accounts().filter(a => !this.archivedIds().has(a.id ?? '')));
  protected isArchived(id: string | undefined): boolean { return this.archivedIds().has(id ?? ''); }
  /** Cash-only accounts (savings, bank) have no positions tab. */
  protected readonly hasPositions = computed(() => this.kind !== 'account' || accountHasPositions(this.account()?.type));
  private readonly tabsRef = viewChild('tabs', {read: ElementRef});

  protected readonly currency = computed(() => this.baseCurrency());
  protected readonly title = computed(() => this.kind === 'account'
    ? this.account()?.name ?? this.summary()?.name ?? ''
    : this.broker()?.name ?? this.summary()?.name ?? '');
  /** The account with its broker image (actions and edit dialog). */
  protected readonly accountWithImage = computed(() => {
    const account = this.account();
    return account ? {...account, broker: this.broker() ?? account.broker} as AccountWithImage : null;
  });
  /** Synchronized account: API-key / address provider, or bank connection (Enable Banking). */
  protected readonly hasSync = computed(() => this.kind === 'account' && (!!this.account()?.sync_provider || !!this.account()?.bank_connection_id));
  protected readonly syncProvider = computed(() => this.account()?.sync_provider || (this.account()?.bank_connection_id ? 'enablebanking' : ''));

  ngOnInit(): void {
    this.route.data.pipe(
      switchMap(data => this.route.paramMap.pipe(map(params => ({kind: (data['kind'] ?? 'account') as ScopeKind, id: params.get('id') ?? ''})))),
      takeUntilDestroyed(this.destroyRef),
    ).subscribe(({kind, id}) => {
      this.kind = kind;
      this.id = id;
      this.accountIds = kind === 'account' ? [id] : undefined;
      this.brokerIds = kind === 'broker' ? [id] : undefined;
      // the tab is kept in the URL: back from a transaction returns to it
      this.tab = this.route.snapshot.queryParamMap.get('tab') ?? 'positions';
      this.detailsVisible = this.route.snapshot.queryParamMap.has('edit');
      this.load();
    });
  }

  /** Scope of the page, kept as stable arrays (inputs of the chart). */
  protected accountIds: string[] | undefined;
  protected brokerIds: string[] | undefined;


  protected load(): void {
    this.loading.set(true);
    this.failed.set(false);
    const summary$: Observable<{summary?: ModelsPortfolioSummary; base?: string; accounts: ModelsPortfolioSummary[]; archived: string[]}> = this.kind === 'account'
      ? this.portfolioService.getPortfolioAccountSummary(this.id).pipe(map(summary => ({summary, base: undefined, accounts: [], archived: []})))
      : forkJoin({
        brokers: this.portfolioService.getPortfolioBrokerSummaries(undefined, [this.id]),
        accounts: this.portfolioService.getPortfolioAccountSummaries(undefined, [this.id]).pipe(catchError(() => of({items: []}))),
        archived: this.accountsService.listAccounts(true, this.id).pipe(
          map(list => list.filter(a => a.archived).map(a => a.id!)), catchError(() => of([] as string[]))),
      }).pipe(map(r => ({summary: r.brokers.items?.find(i => i.id === this.id) ?? r.brokers.items?.[0], base: r.brokers.base_currency, accounts: r.accounts.items ?? [], archived: r.archived})));
    const entity$ = this.kind === 'account'
      ? this.accountsService.getAccount(this.id).pipe(
        switchMap(account => this.brokerImageService.getBrokerWithImage(account.broker).pipe(map(broker => ({account, broker})))))
      : this.brokerService.getBroker(this.id).pipe(
        switchMap(b => this.brokerImageService.getBrokerWithImage(b)),
        map(broker => ({account: undefined, broker})));

    forkJoin({s: summary$, e: entity$}).subscribe({
      next: ({s, e}) => {
        this.summary.set(s.summary);
        this.accounts.set(s.accounts);
        this.archivedIds.set(new Set(s.archived));
        this.account.set(e.account);
        if (this.tab === 'positions' && !this.hasPositions()) {
          this.tab = 'transactions';
        }
        this.broker.set(e.broker);
        this.baseCurrency.set(s.base);
        this.loading.set(false);
        this.loadPositions();
        this.loadTransactions();
        if (this.tab !== 'positions') {
          // back on a tab: bring the tabs into view once rendered
          setTimeout(() => this.tabsRef()?.nativeElement.scrollIntoView({block: 'start'}));
        }
        if (this.hasSync()) {
          this.loadSync();
        }
      },
      error: error => {
        this.loading.set(false);
        this.failed.set(true);
        handleErrors(error, this.notificationService);
      },
    });
  }

  /** Keeps the selected tab in the URL (replaced, no history entry). */
  protected onTab(tab: string | number | undefined): void {
    this.tab = String(tab ?? 'positions');
    void this.router.navigate([], {relativeTo: this.route, queryParams: {tab: this.tab === 'positions' ? null : this.tab},
      queryParamsHandling: 'merge', replaceUrl: true});
  }

  // Tabs

  protected loadPositions(): void {
    this.positionsLoading.set(true);
    this.portfolioService.getPortfolioPositions(this.accountIds, this.brokerIds).subscribe({
      next: p => {
        this.positions.set(p);
        this.baseCurrency.set(this.baseCurrency() ?? p.base_currency);
        this.positionsLoading.set(false);
      },
      error: () => {
        this.positions.set(undefined);
        this.positionsLoading.set(false);
      },
    });
  }

  private loadTransactions(): void {
    this.transactionsLoading.set(true);
    this.transactionsService.getTransactions(1, 10, this.accountIds, this.brokerIds, undefined, undefined, undefined, undefined,
      undefined, undefined, undefined, undefined, undefined, undefined, undefined, undefined, undefined, '-date').subscribe({
      next: page => {
        this.transactions.set(page.items ?? []);
        this.transactionsTotal.set(page.total ?? 0);
        this.transactionsLoading.set(false);
      },
      error: () => {
        this.transactions.set([]);
        this.transactionsLoading.set(false);
      },
    });
  }

  private loadSync(): void {
    this.syncService.getAccountSync(this.id).pipe(catchError(() => of(undefined))).subscribe(s => this.syncSettings.set(s));
    this.loadRuns();
  }

  protected loadRuns(): void {
    this.runsLoading.set(true);
    this.syncService.listAccountSyncRuns(this.id, undefined, undefined, undefined, undefined, undefined, this.runsPage, this.runsPageSize)
      .subscribe({
        next: page => {
          this.runs.set(page.items ?? []);
          this.runsTotal.set(page.total ?? 0);
          this.runsLoading.set(false);
        },
        error: () => {
          this.runs.set([]);
          this.runsLoading.set(false);
        },
      });
  }

  protected onRunsPage(event: {page: number; pageSize: number}): void {
    this.runsPage = event.page;
    this.runsPageSize = event.pageSize;
    this.loadRuns();
  }

  /** The account was deleted from the header menu: back to the list. */
  protected onAccountDeleted(): void {
    this.router.navigate(['/dashboard/accounts']);
  }

  protected openRun(run: ModelsSyncRun): void {
    this.router.navigate(['/dashboard/sync', run.id]);
  }

  protected openTransaction(t: ModelsTransaction): void {
    this.router.navigate(['/dashboard/transactions', t.id]);
  }

  protected transactionsQuery(): Record<string, string> {
    return this.kind === 'account' ? {account_id: this.id} : {broker_id: this.id};
  }
}

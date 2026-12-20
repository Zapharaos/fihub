import {ChangeDetectionStrategy, Component, computed, effect, inject, input, model, output, signal, untracked} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {MultiSelect} from 'primeng/multiselect';
import {Button} from 'primeng/button';
import {catchError, forkJoin, of} from 'rxjs';
import {PortfolioService} from '@core/api';
import {EMPTY_VIEW_FILTER, filterCount, ViewAccount, ViewFilter} from './view-filter';

interface Option {
  id: string;
  name: string;
  detail?: string;
}

/**
 * Elements to leave out of the current view (accounts, brokers, assets of the scope). Loads its options from the
 * portfolio; `accounts` emits the accounts of the scope (to resolve the filter with viewScope).
 */
@Component({
  selector: 'app-view-filters',
  imports: [FormsModule, TranslatePipe, MultiSelect, Button],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="flex flex-col gap-4">
      <p class="text-xs text-surface-500 m-0">{{ 'view.filters.hint' | translate }}</p>
      @for (kind of kinds(); track kind) {
        <section class="flex flex-col gap-1.5">
          <label [for]="'vf-' + kind" class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'view.filters.' + kind | translate }}</label>
          <p-multiselect [inputId]="'vf-' + kind" size="small" appendTo="body" [options]="options()[kind]" optionLabel="name" optionValue="id"
                         [filter]="true" filterBy="name,detail" [showToggleAll]="false" display="chip" styleClass="w-full" [maxSelectedLabels]="3" [panelStyle]="{maxWidth: '22rem'}"
                         [ngModel]="filter()[kind]" (ngModelChange)="set(kind, $event)" [placeholder]="'view.filters.none' | translate">
            <ng-template #item let-o>
              <span class="flex items-center gap-2 min-w-0">
                <span class="truncate">{{ o.name }}</span>
                @if (o.detail) { <span class="text-xs text-surface-500 truncate">{{ o.detail }}</span> }
              </span>
            </ng-template>
          </p-multiselect>
        </section>
      }
      @if (count()) {
        <p-button size="small" severity="secondary" [text]="true" icon="pi pi-filter-slash" [label]="'view.filters.clear' | translate"
                  (click)="filter.set(empty)" />
      }
    </div>
  `,
})
export class ViewFiltersComponent {
  private readonly portfolioService = inject(PortfolioService);

  /** Scope of the page (undefined: every account). */
  readonly accountIds = input<string[] | undefined>(undefined);
  readonly brokerIds = input<string[] | undefined>(undefined);
  /** Kinds of elements which can be left out. */
  readonly kinds = input<('accounts' | 'brokers' | 'assets')[]>(['accounts', 'brokers', 'assets']);
  readonly filter = model<ViewFilter>(EMPTY_VIEW_FILTER);
  /** Accounts of the scope, once loaded. */
  readonly accounts = output<ViewAccount[]>();

  protected readonly empty = EMPTY_VIEW_FILTER;
  protected readonly count = computed(() => filterCount(this.filter()));
  protected readonly options = signal<Record<'accounts' | 'brokers' | 'assets', Option[]>>({accounts: [], brokers: [], assets: []});

  constructor() {
    // loads once per scope: the inputs may be new arrays with the same ids
    let loaded: string | undefined;
    effect(() => {
      const accountIds = this.accountIds();
      const brokerIds = this.brokerIds();
      const key = JSON.stringify([accountIds ?? null, brokerIds ?? null]);
      if (key !== loaded) {
        loaded = key;
        untracked(() => this.load(accountIds, brokerIds));
      }
    });
  }

  private load(accountIds?: string[], brokerIds?: string[]): void {
    forkJoin({
      accounts: this.portfolioService.getPortfolioAccountSummaries(accountIds, brokerIds).pipe(catchError(() => of({items: []}))),
      positions: this.portfolioService.getPortfolioPositions(accountIds, brokerIds).pipe(catchError(() => of({positions: []}))),
    }).subscribe(({accounts, positions}) => {
      const items = accounts.items ?? [];
      const brokers = new Map<string, string>();
      for (const a of items) {
        brokers.set(a.broker_id ?? '', a.broker_name ?? '');
      }
      this.options.set({
        accounts: items.map(a => ({id: a.id ?? '', name: a.name ?? '', detail: a.broker_name})),
        brokers: [...brokers].map(([id, name]) => ({id, name})),
        assets: (positions.positions ?? []).map(p => ({id: p.asset_id ?? '', name: p.symbol || p.name || '', detail: p.symbol ? p.name : undefined})),
      });
      this.accounts.emit(items.map(a => ({id: a.id ?? '', brokerId: a.broker_id ?? ''})));
    });
  }

  protected set(kind: keyof ViewFilter, ids: string[] | null): void {
    this.filter.set({...this.filter(), [kind]: ids ?? []});
  }
}

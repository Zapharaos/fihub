import {Component, computed, inject, input} from '@angular/core';
import {toObservable, toSignal} from '@angular/core/rxjs-interop';
import {RouterLink} from '@angular/router';
import {TranslatePipe} from '@ngx-translate/core';
import {catchError, map, of, switchMap} from 'rxjs';
import {Button} from 'primeng/button';
import {TransactionsService} from '@core/api';
import {UNCATEGORIZED} from '../spending-utils';

/** Button to the payments without category (of some accounts or brokers), with their number. Nothing when there are none. */
@Component({
  selector: 'app-uncategorized-link',
  imports: [RouterLink, TranslatePipe, Button],
  host: {'[class.hidden]': '!count()'},
  template: `
    @if (count()) {
      <p-button size="small" severity="secondary" [outlined]="true" icon="pi pi-tags" [label]="'spending.to-categorize' | translate: {count: count()}"
                styleClass="shrink-0 whitespace-nowrap" routerLink="/dashboard/transactions"
                [queryParams]="{category_id: uncategorized, account_id: accountIds(), broker_id: brokerIds()}" />
    }
  `,
})
export class UncategorizedLinkComponent {
  private readonly transactionsService = inject(TransactionsService);

  protected readonly uncategorized = UNCATEGORIZED;
  readonly accountIds = input<string[]>();
  readonly brokerIds = input<string[]>();
  /** Any new value counts the payments again. */
  readonly refresh = input<unknown>();

  private readonly target = computed(() => ({accountIds: this.accountIds(), brokerIds: this.brokerIds(), refresh: this.refresh()}),
    {equal: (a, b) => a.refresh === b.refresh && `${a.accountIds}|${a.brokerIds}` === `${b.accountIds}|${b.brokerIds}`});
  protected readonly count = toSignal(toObservable(this.target).pipe(
    switchMap(({accountIds, brokerIds}) => this.transactionsService.getTransactions(1, 1, accountIds, brokerIds, undefined, undefined, undefined,
      undefined, undefined, undefined, undefined, undefined, undefined, undefined, undefined, undefined, undefined, undefined, [UNCATEGORIZED]).pipe(
      map(page => page.total ?? 0),
      catchError(() => of(0)), // a shortcut: the page does not fail without it
    )),
  ), {initialValue: 0});
}

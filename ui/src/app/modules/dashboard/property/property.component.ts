import {Component, computed, inject, OnInit, signal} from '@angular/core';
import {RouterLink} from '@angular/router';
import {TranslatePipe} from '@ngx-translate/core';
import {Observable} from 'rxjs';
import {Button} from 'primeng/button';
import {ModelsLoan, ModelsLoanDetail, ModelsProperties, ModelsProperty, ModelsPropertyDetail, PortfolioService} from '@core/api';
import {InfoHintComponent} from '@shared/components/info-hint/info-hint.component';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {PercentValuePipe} from '@shared/pipes/percent-value.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {ConfirmService} from '@shared/services/confirm.service';
import {NotificationService} from '@shared/services/notification.service';
import {toIsoDay} from '@shared/utils/date';
import {num} from '@shared/utils/portfolio-charts';
import {LoanFormDialogComponent} from './loan-form-dialog.component';
import {showPropertyError} from './property-errors';
import {PropertyFormDialogComponent} from './property-form-dialog.component';

/** Properties and loans of the user, with their figures of today: the net worth of the dashboard counts them. */
@Component({
  selector: 'app-property',
  imports: [RouterLink, TranslatePipe, Button, InfoHintComponent, ListSkeletonComponent, MoneyPipe, PercentValuePipe, UtcDatePipe,
    LoanFormDialogComponent, PropertyFormDialogComponent],
  templateUrl: './property.component.html',
})
export class PropertyComponent implements OnInit {
  private readonly portfolioService = inject(PortfolioService);
  private readonly confirmService = inject(ConfirmService);
  private readonly notificationService = inject(NotificationService);

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly data = signal<ModelsProperties>({});
  protected readonly properties = computed(() => this.data().properties ?? []);
  protected readonly loans = computed(() => this.data().loans ?? []);
  /** Undefined: a figure is unknown (no exchange rate), a total without it would be wrong. */
  protected readonly totals = computed(() => {
    const value = this.properties().map(p => p.value);
    const debt = this.loans().map(l => l.remaining);
    if ([...value, ...debt].some(v => !v)) {
      return undefined;
    }
    const sum = (list: (string | undefined)[]) => list.reduce((total, v) => total + num(v), 0);
    return {value: sum(value).toFixed(2), debt: sum(debt).toFixed(2), equity: (sum(value) - sum(debt)).toFixed(2)};
  });

  /** Property / loan of the open dialog (without id: a new one, undefined: closed). */
  protected readonly editedProperty = signal<ModelsProperty | undefined>(undefined);
  protected readonly editedLoan = signal<ModelsLoan | undefined>(undefined);

  ngOnInit(): void {
    this.load();
  }

  protected load(): void {
    this.portfolioService.getProperties().subscribe({
      next: data => {
        this.data.set(data);
        this.failed.set(false);
        this.loading.set(false);
      },
      error: () => {
        this.failed.set(true);
        this.loading.set(false);
      },
    });
  }

  protected saved(): void {
    this.editedProperty.set(undefined);
    this.editedLoan.set(undefined);
    this.load();
  }

  protected propertyName(id: string | undefined): string | undefined {
    return this.properties().find(p => p.id === id)?.name;
  }

  /** The last estimate, if any. */
  protected estimatedOn(p: ModelsPropertyDetail): string | undefined {
    return p.valuations?.at(-1)?.date;
  }

  /** The rate of the day: the one of the last change made, else the first one. */
  protected rate(l: ModelsLoanDetail): string | undefined {
    const today = toIsoDay(new Date());
    return l.changes?.filter(c => c.rate && c.date! <= today).at(-1)?.rate ?? l.rate;
  }

  protected repaid(l: ModelsLoanDetail): string | undefined {
    const end = [l.closed_on, l.ends_on].filter(d => d).sort()[0];
    return end && end <= toIsoDay(new Date()) ? end : undefined;
  }

  protected deleteProperty(event: Event, property: ModelsProperty): void {
    this.confirmDelete(event, 'property.delete-property', property.name, this.portfolioService.deleteProperty(property.id!));
  }

  protected deleteLoan(event: Event, loan: ModelsLoan): void {
    this.confirmDelete(event, 'property.delete-loan', loan.name, this.portfolioService.deleteLoan(loan.id!));
  }

  private confirmDelete(event: Event, message: string, name: string | undefined, request: Observable<unknown>): void {
    this.confirmService.showDeleteConfirmation({
      event, message, messageParams: {name},
      accept: () => request.subscribe({
        next: () => this.load(),
        error: e => showPropertyError(e, this.notificationService),
      }),
    });
  }
}

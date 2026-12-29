import {Component, computed, inject, input, signal} from '@angular/core';
import {toObservable, toSignal, takeUntilDestroyed} from '@angular/core/rxjs-interop';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, forkJoin, of, Subject, merge, switchMap} from 'rxjs';
import {ModelsSpendingCategory, ModelsSpendingPayment, SpendingService} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors} from '@shared/utils/errors';
import {categoryOptions, isIncome} from '../spending-utils';
import {PaymentCategoryComponent} from './payment-category.component';

/** Spending category of a transaction of a bank account. Nothing for what is not a payment (e.g. an internal transfer). */
@Component({
  selector: 'app-transaction-category',
  imports: [TranslatePipe, PaymentCategoryComponent],
  template: `
    @if (payment(); as p) {
      <section class="section-card p-5 flex flex-col gap-3" data-testid="transaction-category">
        <h2 class="section-title">{{ 'spending.category-label' | translate }}</h2>
        <div><app-payment-category [payment]="p" [options]="options()" (categoryChange)="setCategory($event)" /></div>
        @if (!p.counted && !isIncome(p, categories())) { <span class="text-xs text-surface-500">{{ 'spending.not-counted' | translate }}</span> }
      </section>
    }
  `,
})
export class TransactionCategoryComponent {
  private readonly spendingService = inject(SpendingService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
  private readonly langChange = toSignal(this.translate.onLangChange);
  private readonly reload = new Subject<void>();

  readonly transactionId = input.required<string>();
  readonly date = input.required<string>();

  protected readonly payment = signal<ModelsSpendingPayment | undefined>(undefined);
  protected readonly isIncome = isIncome;
  protected readonly categories = signal<ModelsSpendingCategory[]>([]);
  protected readonly options = computed(() => {
    this.langChange();
    return categoryOptions(this.categories(), this.translate);
  });
  private readonly target = computed(() => ({id: this.transactionId(), month: this.date().slice(0, 7)}), {equal: (a, b) => a.id === b.id && a.month === b.month});

  constructor() {
    merge(toObservable(this.target), this.reload).pipe(
      switchMap(() => forkJoin({
        payments: this.spendingService.listSpendingPayments(this.target().month, 1),
        categories: this.spendingService.listSpendingCategories(),
      }).pipe(catchError(() => of({payments: [], categories: []})))), // the page does not fail without it
      takeUntilDestroyed(),
    ).subscribe(({payments, categories}) => {
      this.categories.set(categories);
      this.payment.set((payments as ModelsSpendingPayment[]).find(p => p.id === this.transactionId()));
    });
  }

  protected setCategory(categoryId: string): void {
    this.spendingService.setPaymentCategory(this.transactionId(), {category_id: categoryId}).subscribe({
      next: () => this.reload.next(),
      error: e => {
        handleErrors(e, this.notificationService);
        this.reload.next();
      },
    });
  }
}

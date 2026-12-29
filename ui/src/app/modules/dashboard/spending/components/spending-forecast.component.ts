import {Component, computed, inject, input} from '@angular/core';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {ModelsSpendingAnalysis} from '@core/api';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {CategoryOption} from '../spending-utils';
import {CategoryIconComponent} from './category-icon.component';

/** Estimated end of the current month, with the budgets which should be exceeded. */
@Component({
  selector: 'app-spending-forecast',
  imports: [TranslatePipe, CategoryIconComponent, MoneyPipe, UtcDatePipe],
  template: `
    <section class="section-card p-5 flex flex-col gap-4" data-testid="spending-forecast">
      <h2 class="text-sm font-semibold m-0">{{ 'spending.forecast.title' | translate }}</h2>
      @let f = view();
        <div class="grid lg:grid-cols-2 gap-6 max-md:gap-4">
          <div class="flex flex-col gap-3">
            <div class="flex flex-col gap-1">
              <span class="text-2xl font-semibold amount ![font-family:inherit]">{{ f.total | money: currency() }}</span>
              <span class="text-sm text-surface-500">{{ 'spending.forecast.' + f.key | translate: {amount: f.diff | money: currency(), average: f.average | money: currency(), count: f.months} }}</span>
            </div>
            <dl class="m-0 flex flex-col gap-1.5 text-sm">
              <div class="flex justify-between gap-3"><dt class="text-surface-500">{{ 'spending.forecast.spent' | translate }}</dt><dd class="m-0 amount whitespace-nowrap">{{ f.spent | money: currency() }}</dd></div>
              <div class="flex justify-between gap-3"><dt class="text-surface-500">{{ 'spending.forecast.recurring' | translate }}</dt><dd class="m-0 amount whitespace-nowrap">+ {{ f.recurring | money: currency() }}</dd></div>
              <div class="flex justify-between gap-3"><dt class="text-surface-500">{{ 'spending.forecast.usual' | translate: {count: f.days_left} }}</dt><dd class="m-0 amount whitespace-nowrap">+ {{ f.usual | money: currency() }}</dd></div>
            </dl>
          </div>
          @if (f.budgets?.length) {
            <div class="flex flex-col gap-2 text-sm">
              <h3 class="text-sm font-medium m-0">{{ 'spending.forecast.budgets' | translate }}</h3>
              <ul class="m-0 p-0 list-none flex flex-col gap-2">
                @for (b of f.over; track b.category_id) {
                  <li class="flex items-start gap-2">
                    <app-category-icon [icon]="icon(b.category_id)" />
                    <span class="flex flex-col"><span class="font-medium">{{ label(b.category_id) }}</span>
                      <span class="text-xs text-red-600 dark:text-red-400"><i class="pi pi-exclamation-triangle !text-xs mr-1" aria-hidden="true"></i>{{ 'spending.forecast.' + b.key
                        | translate: {date: (b.over_on | utcDate: {day: 'numeric', month: 'long'}), total: b.total | money: currency(), budget: b.budget | money: currency()} }}</span></span>
                  </li>
                } @empty {
                  <li class="text-surface-500"><i class="pi pi-check-circle mr-1.5 text-green-700 dark:text-green-400" aria-hidden="true"></i>{{ 'spending.forecast.within' | translate }}</li>
                }
              </ul>
            </div>
          }
        </div>
    </section>
  `,
})
export class SpendingForecastComponent {
  private readonly translate = inject(TranslateService);

  readonly forecast = input.required<NonNullable<ModelsSpendingAnalysis['forecast']>>();
  readonly options = input.required<CategoryOption[]>();
  readonly currency = input<string>();

  private readonly optionsById = computed(() => new Map(this.options().map(o => [o.id, o])));
  protected readonly view = computed(() => {
    const f = this.forecast();
    const diff = Number(f.total) - Number(f.average);
    return {...f, diff: Math.abs(diff).toFixed(2), key: diff > 0 ? 'more' : 'less',
      over: (f.budgets ?? []).filter(b => Number(b.total) > Number(b.budget))
        .map(b => ({...b, key: Number(b.spent) > Number(b.budget) ? 'already-over' : 'over-on'}))};
  });

  protected label(id: string | undefined): string {
    return this.optionsById().get(id ?? '')?.label ?? this.translate.instant('spending.uncategorized');
  }

  protected icon(id: string | undefined): string {
    return this.optionsById().get(id ?? '')?.icon ?? '❔';
  }
}

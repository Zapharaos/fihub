import {Component, computed, inject, input, output} from '@angular/core';
import {toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {Select} from 'primeng/select';
import {ModelsSpendingPayment} from '@core/api';
import {CategoryOption, groupedOptions} from '../spending-utils';
import {CategoryIconComponent} from './category-icon.component';

/** Select of the category of a payment. Emits the chosen one (empty: back to the automatic one). */
@Component({
  selector: 'app-payment-category',
  imports: [FormsModule, TranslatePipe, Select, CategoryIconComponent],
  template: `
    @let p = payment();
    <p-select [options]="choices()" optionValue="id" optionLabel="label" [group]="grouped()" [filter]="true" filterBy="label" appendTo="body" size="small"
              class="w-full" styleClass="w-full" [ngModel]="p.category_id ?? null" (ngModelChange)="categoryChange.emit($event)"
              [placeholder]="(grouped() ? 'spending.other-income' : 'spending.uncategorized') | translate" [ariaLabel]="'spending.category-of' | translate: {name: p.counterparty || p.description}">
      <ng-template #selectedItem let-o><app-category-icon class="mr-2" [icon]="o.icon" />{{ o.label }}</ng-template>
      <ng-template #item let-o><app-category-icon class="mr-2" [icon]="o.icon" />{{ o.label }}</ng-template>
    </p-select>
    @if (p.category_id && p.manual) {
      <span class="block mt-1 text-xs text-surface-500">{{ 'spending.manual' | translate }}</span>
    }
  `,
})
export class PaymentCategoryComponent {
  private readonly translate = inject(TranslateService);
  private readonly langChange = toSignal(this.translate.onLangChange);

  readonly payment = input.required<ModelsSpendingPayment>();
  readonly options = input.required<CategoryOption[]>();
  readonly categoryChange = output<string>();

  /** Money in goes to the income, or is a refund deducted from the spending. Money out only has the categories of the spending. */
  protected readonly grouped = computed(() => !!this.payment().amount?.startsWith('-') || this.options().some(o => o.income && o.id === this.payment().category_id));
  /** "automatic" only makes sense after a manual choice. */
  protected readonly choices = computed(() => {
    this.langChange();
    const automatic = this.payment().manual ? [{id: '', label: this.translate.instant('spending.automatic') as string, icon: '🔄'}] : [];
    if (!this.grouped()) {
      return [...automatic, ...this.options().filter(o => !o.income)];
    }
    return groupedOptions(this.options(), this.translate, true).map((group, i) => i ? {...group, label: this.translate.instant('spending.refund-of') as string} : {...group, items: [...automatic, ...group.items]});
  });
}

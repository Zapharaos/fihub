import {Component, inject, input, OnInit, output, signal} from '@angular/core';
import {FormArray, FormBuilder, ReactiveFormsModule, Validators} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {finalize} from 'rxjs';
import {Button} from 'primeng/button';
import {DatePicker} from 'primeng/datepicker';
import {Dialog} from 'primeng/dialog';
import {InputText} from 'primeng/inputtext';
import {Message} from 'primeng/message';
import {Select} from 'primeng/select';
import {ModelsProperty, ModelsPropertyInput, ModelsPropertyValuation, PortfolioService} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {DEFAULT_CURRENCY, FIAT_CURRENCIES, normalizeCurrency} from '@shared/utils/currency';
import {fromIsoDay, toIsoDay} from '@shared/utils/date';
import {normalizeDecimal} from '@shared/utils/decimal';
import {currencyValidator, decimalValidator} from '@shared/validators/decimal';
import {showPropertyError} from './property-errors';

/** Create / edit a property and its dated estimates (dialog, open as long as it is displayed). */
@Component({
  selector: 'app-property-form-dialog',
  imports: [ReactiveFormsModule, TranslatePipe, Button, DatePicker, Dialog, InputText, Message, Select],
  templateUrl: './property-form-dialog.component.html',
})
export class PropertyFormDialogComponent implements OnInit {
  private readonly fb = inject(FormBuilder);
  private readonly portfolioService = inject(PortfolioService);
  private readonly notificationService = inject(NotificationService);

  /** Without id: a new one. */
  readonly property = input.required<ModelsProperty>();
  readonly saved = output<void>();
  readonly closed = output<void>();

  protected readonly saving = signal(false);
  protected readonly today = new Date();
  protected readonly currencies = FIAT_CURRENCIES;
  readonly form = this.fb.group({
    name: ['', [Validators.required, Validators.maxLength(100)]],
    currency: [DEFAULT_CURRENCY as string | null, [Validators.required, currencyValidator()]],
    purchased_on: [null as Date | null, Validators.required],
    purchase_price: ['', [Validators.required, decimalValidator(true)]],
    fees: ['', decimalValidator()],
    share: ['100', [Validators.required, decimalValidator(true), Validators.max(100)]],
    sold_on: [null as Date | null],
    valuations: this.fb.array([] as ReturnType<PropertyFormDialogComponent['valuation']>[]),
  });

  protected get valuations(): FormArray {
    return this.form.controls.valuations;
  }

  ngOnInit(): void {
    const p = this.property();
    this.form.patchValue({
      name: p.name ?? '', currency: p.currency ?? DEFAULT_CURRENCY, purchased_on: fromIsoDay(p.purchased_on), purchase_price: p.purchase_price ?? '',
      fees: p.fees === '0' ? '' : p.fees ?? '', share: p.share ?? '100', sold_on: fromIsoDay(p.sold_on),
    });
    // the last one first
    [...p.valuations ?? []].reverse().forEach(v => this.valuations.push(this.valuation(v)));
  }

  private valuation(v?: ModelsPropertyValuation) {
    return this.fb.group({
      date: [v ? fromIsoDay(v.date) : this.today, Validators.required],
      value: [v?.value ?? '', [Validators.required, decimalValidator()]],
    });
  }

  protected addValuation(): void {
    this.valuations.insert(0, this.valuation());
  }

  protected invalid(name: string): boolean {
    const control = this.form.get(name);
    return !!control && control.touched && control.invalid;
  }

  buildInput(): ModelsPropertyInput {
    const v = this.form.getRawValue();
    return {
      name: v.name!.trim(), currency: normalizeCurrency(v.currency)!, purchased_on: toIsoDay(v.purchased_on!),
      purchase_price: normalizeDecimal(v.purchase_price)!, fees: normalizeDecimal(v.fees) ?? '0', share: normalizeDecimal(v.share)!,
      sold_on: v.sold_on ? toIsoDay(v.sold_on) : undefined,
      valuations: v.valuations.map(e => ({date: toIsoDay(e.date!), value: normalizeDecimal(e.value)!})),
    };
  }

  submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    const id = this.property().id;
    this.saving.set(true);
    (id ? this.portfolioService.updateProperty(id, this.buildInput()) : this.portfolioService.createProperty(this.buildInput()))
      .pipe(finalize(() => this.saving.set(false)))
      .subscribe({next: () => this.saved.emit(), error: e => showPropertyError(e, this.notificationService)});
  }
}

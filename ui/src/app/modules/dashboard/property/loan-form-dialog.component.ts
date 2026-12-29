import {Component, inject, input, OnInit, output, signal} from '@angular/core';
import {AbstractControl, FormArray, FormBuilder, ReactiveFormsModule, Validators} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {finalize} from 'rxjs';
import {Button} from 'primeng/button';
import {DatePicker} from 'primeng/datepicker';
import {Dialog} from 'primeng/dialog';
import {InputText} from 'primeng/inputtext';
import {Message} from 'primeng/message';
import {Select} from 'primeng/select';
import {ModelsLoan, ModelsLoanChange, ModelsLoanInput, ModelsProperty, PortfolioService} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {DEFAULT_CURRENCY, FIAT_CURRENCIES, normalizeCurrency} from '@shared/utils/currency';
import {fromIsoDay, toIsoDay} from '@shared/utils/date';
import {normalizeDecimal} from '@shared/utils/decimal';
import {currencyValidator, decimalValidator} from '@shared/validators/decimal';
import {showPropertyError} from './property-errors';

/** A change repays capital, or sets a new rate or payment. */
const changesSomething = ({value}: AbstractControl) => value.repaid || value.rate || value.payment ? null : {required: true};

/** Create / edit a loan (dialog, open as long as it is displayed). */
@Component({
  selector: 'app-loan-form-dialog',
  imports: [ReactiveFormsModule, TranslatePipe, Button, DatePicker, Dialog, InputText, Message, Select],
  templateUrl: './loan-form-dialog.component.html',
})
export class LoanFormDialogComponent implements OnInit {
  private readonly fb = inject(FormBuilder);
  private readonly portfolioService = inject(PortfolioService);
  private readonly notificationService = inject(NotificationService);

  /** Without id: a new one. */
  readonly loan = input.required<ModelsLoan>();
  readonly properties = input<ModelsProperty[]>([]);
  readonly saved = output<void>();
  readonly closed = output<void>();

  protected readonly saving = signal(false);
  protected readonly today = new Date();
  protected readonly currencies = FIAT_CURRENCIES;
  readonly form = this.fb.group({
    name: ['', [Validators.required, Validators.maxLength(100)]],
    property_id: [null as string | null],
    currency: [DEFAULT_CURRENCY as string | null, [Validators.required, currencyValidator()]],
    amount: ['', [Validators.required, decimalValidator(true)]],
    rate: ['', [Validators.required, decimalValidator()]],
    started_on: [null as Date | null, Validators.required],
    months: ['', [Validators.required, Validators.pattern(/^\d+$/), Validators.min(1), Validators.max(600)]],
    payment: ['', decimalValidator(true)],
    insurance: ['', decimalValidator()],
    share: ['100', [Validators.required, decimalValidator(true), Validators.max(100)]],
    closed_on: [null as Date | null],
    changes: this.fb.array([] as ReturnType<LoanFormDialogComponent['change']>[]),
  });
  protected readonly afterChange = [
    {value: false, label: 'property.form.change-same-end'},
    {value: true, label: 'property.form.change-same-payment'},
  ];

  protected get changes(): FormArray {
    return this.form.controls.changes;
  }

  ngOnInit(): void {
    const l = this.loan();
    this.form.patchValue({
      name: l.name ?? '', property_id: l.property_id ?? null, currency: l.currency ?? DEFAULT_CURRENCY, amount: l.amount ?? '', rate: l.rate ?? '',
      started_on: fromIsoDay(l.started_on), months: l.months ? String(l.months) : '', payment: l.payment ?? '',
      insurance: l.insurance === '0' ? '' : l.insurance ?? '', share: l.share ?? '100', closed_on: fromIsoDay(l.closed_on),
    });
    // the last one first
    [...l.changes ?? []].reverse().forEach(c => this.changes.push(this.change(c)));
  }

  private change(c?: ModelsLoanChange) {
    return this.fb.group({
      date: [c ? fromIsoDay(c.date) : this.today, Validators.required],
      repaid: [c?.repaid === '0' ? '' : c?.repaid ?? '', decimalValidator(true)],
      rate: [c?.rate ?? '', decimalValidator()],
      payment: [c?.payment ?? '', decimalValidator(true)],
      keep_payment: [c?.keep_payment ?? false],
    }, {validators: changesSomething});
  }

  protected addChange(): void {
    this.changes.insert(0, this.change());
  }

  /** A new loan usually has the owners, the currency and the day of its property. */
  protected onProperty(id: string | null): void {
    const property = this.properties().find(p => p.id === id);
    if (property && !this.loan().id) {
      this.form.patchValue({share: property.share, currency: property.currency});
      if (!this.form.value.started_on) {
        this.form.patchValue({started_on: fromIsoDay(property.purchased_on)});
      }
    }
  }

  protected invalid(name: string): boolean {
    const control = this.form.get(name);
    return !!control && control.touched && control.invalid;
  }

  buildInput(): ModelsLoanInput {
    const v = this.form.getRawValue();
    return {
      name: v.name!.trim(), property_id: v.property_id ?? undefined, currency: normalizeCurrency(v.currency)!, amount: normalizeDecimal(v.amount)!,
      rate: normalizeDecimal(v.rate)!, started_on: toIsoDay(v.started_on!), months: Number(v.months),
      payment: normalizeDecimal(v.payment) ?? undefined, insurance: normalizeDecimal(v.insurance) ?? '0', share: normalizeDecimal(v.share)!,
      closed_on: v.closed_on ? toIsoDay(v.closed_on) : undefined,
      changes: v.changes.map(c => ({
        date: toIsoDay(c.date!), repaid: normalizeDecimal(c.repaid) ?? '0', rate: normalizeDecimal(c.rate) ?? undefined,
        payment: normalizeDecimal(c.payment) ?? undefined, keep_payment: !!c.keep_payment,
      })),
    };
  }

  submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    const id = this.loan().id;
    this.saving.set(true);
    (id ? this.portfolioService.updateLoan(id, this.buildInput()) : this.portfolioService.createLoan(this.buildInput()))
      .pipe(finalize(() => this.saving.set(false)))
      .subscribe({next: () => this.saved.emit(), error: e => showPropertyError(e, this.notificationService)});
  }
}

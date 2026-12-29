import {Component, inject, input, OnInit, output, signal} from '@angular/core';
import {FormBuilder, ReactiveFormsModule, Validators} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {finalize} from 'rxjs';
import {Button} from 'primeng/button';
import {Checkbox} from 'primeng/checkbox';
import {DatePicker} from 'primeng/datepicker';
import {Dialog} from 'primeng/dialog';
import {InputText} from 'primeng/inputtext';
import {Message} from 'primeng/message';
import {MultiSelect} from 'primeng/multiselect';
import {Select} from 'primeng/select';
import {ModelsAccount, ModelsGoalDetail, ModelsGoalInput, PortfolioService} from '@core/api';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {NotificationService} from '@shared/services/notification.service';
import {DEFAULT_CURRENCY, FIAT_CURRENCIES, normalizeCurrency} from '@shared/utils/currency';
import {fromIsoDay, toIsoDay} from '@shared/utils/date';
import {normalizeDecimal} from '@shared/utils/decimal';
import {currencyValidator, decimalValidator} from '@shared/validators/decimal';
import {showGoalError} from './goal-errors';

/** Neutral assumptions of a new goal, in % a year: never taken from the past performance of the user. */
const DEFAULT_RETURN = '4';
const DEFAULT_INFLATION = '2';
/** Limits of the API. */
const MAX_RATE = 30;
const MAX_YEARS = 60;

/** Create / edit a goal and the assumptions of its projection (dialog, open as long as it is displayed). */
@Component({
  selector: 'app-goal-form-dialog',
  imports: [ReactiveFormsModule, TranslatePipe, Button, Checkbox, DatePicker, Dialog, InputText, Message, MultiSelect, Select, MoneyPipe],
  templateUrl: './goal-form-dialog.component.html',
})
export class GoalFormDialogComponent implements OnInit {
  private readonly fb = inject(FormBuilder);
  private readonly portfolioService = inject(PortfolioService);
  private readonly notificationService = inject(NotificationService);

  /** Without id: a new one. */
  readonly goal = input.required<ModelsGoalDetail>();
  readonly accounts = input.required<ModelsAccount[]>();
  readonly saved = output<void>();
  readonly closed = output<void>();

  protected readonly saving = signal(false);
  protected readonly currencies = FIAT_CURRENCIES;
  protected readonly minDate = fromToday(0, 1);
  protected readonly maxDate = fromToday(MAX_YEARS, 0);
  readonly form = this.fb.group({
    name: ['', [Validators.required, Validators.maxLength(100)]],
    currency: [DEFAULT_CURRENCY as string | null, [Validators.required, currencyValidator()]],
    target: ['', [Validators.required, decimalValidator(true)]],
    target_date: [null as Date | null, Validators.required],
    monthly: ['', decimalValidator()],
    return_rate: [DEFAULT_RETURN, [Validators.required, decimalValidator(), Validators.max(MAX_RATE)]],
    inflation: [DEFAULT_INFLATION, [Validators.required, decimalValidator(), Validators.max(MAX_RATE)]],
    all_accounts: [true],
    account_ids: [[] as string[]],
  }, {validators: group => group.value.all_accounts || group.value.account_ids?.length ? null : {accounts: true}});

  ngOnInit(): void {
    const g = this.goal();
    this.form.patchValue({
      name: g.name ?? '', currency: g.currency ?? DEFAULT_CURRENCY, target: g.target ?? '', target_date: fromIsoDay(g.target_date), monthly: g.monthly ?? '',
      return_rate: g.return_rate ?? DEFAULT_RETURN, inflation: g.inflation ?? DEFAULT_INFLATION, all_accounts: g.all_accounts ?? true, account_ids: g.account_ids ?? [],
    });
  }

  protected invalid(name: string): boolean {
    const control = this.form.get(name);
    return !!control && control.touched && control.invalid;
  }

  buildInput(): ModelsGoalInput {
    const v = this.form.getRawValue();
    return {
      name: v.name!.trim(), currency: normalizeCurrency(v.currency)!, target: normalizeDecimal(v.target)!, target_date: toIsoDay(v.target_date!),
      monthly: normalizeDecimal(v.monthly) ?? undefined, return_rate: normalizeDecimal(v.return_rate)!, inflation: normalizeDecimal(v.inflation)!,
      all_accounts: !!v.all_accounts, account_ids: v.all_accounts ? [] : v.account_ids!,
    };
  }

  submit(): void {
    if (this.form.invalid || this.saving()) {
      this.form.markAllAsTouched();
      return;
    }
    const id = this.goal().id;
    this.saving.set(true);
    (id ? this.portfolioService.updateGoal(id, this.buildInput()) : this.portfolioService.createGoal(this.buildInput()))
      .pipe(finalize(() => this.saving.set(false)))
      .subscribe({next: () => this.saved.emit(), error: e => showGoalError(e, this.notificationService)});
  }
}

function fromToday(years: number, days: number): Date {
  const now = new Date();
  return new Date(now.getFullYear() + years, now.getMonth(), now.getDate() + days);
}

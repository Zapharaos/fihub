import {NgTemplateOutlet} from '@angular/common';
import {Component, computed, DestroyRef, inject, input, OnInit, output, signal} from '@angular/core';
import {takeUntilDestroyed, toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {finalize} from 'rxjs';
import {Button} from 'primeng/button';
import {Select} from 'primeng/select';
import {TableModule} from 'primeng/table';
import {Tooltip} from 'primeng/tooltip';
import {ModelsSpending, ModelsSpendingAnalysis, SpendingService} from '@core/api';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors} from '@shared/utils/errors';
import {addMonths, budgetHistory, CategoryOption, monthLabel, monthlyCost} from '../spending-utils';
import {CategoryIconComponent} from './category-icon.component';

/** Times between two recurring payments: weeks or months. */
const PERIODS = ['1w', '2w', '1m', '2m', '3m', '6m', '12m'];

/** Estimated end of the month, recurring payments, and how the budgets were kept over the last 12 months. */
@Component({
  selector: 'app-spending-analysis',
  imports: [NgTemplateOutlet, FormsModule, RouterLink, TranslatePipe, Button, Select, TableModule, Tooltip, CategoryIconComponent, MoneyPipe, UtcDatePipe],
  templateUrl: './spending-analysis.component.html',
})
export class SpendingAnalysisComponent implements OnInit {
  private readonly spendingService = inject(SpendingService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly langChange = toSignal(this.translate.onLangChange);

  readonly analysis = input.required<ModelsSpendingAnalysis>();
  readonly options = input.required<CategoryOption[]>();
  /** The user said that a payee is recurring, or not: the analysis has to be loaded again. */
  readonly changed = output<void>();

  protected readonly saving = signal(false);
  protected readonly picked = signal<string | null>(null);
  protected readonly failed = signal(false);
  private readonly year = signal<ModelsSpending | undefined>(undefined);
  private readonly optionsById = computed(() => new Map(this.options().map(o => [o.id, o])));

  protected readonly forecast = computed(() => {
    const f = this.analysis().forecast;
    if (!f) {
      return undefined;
    }
    const diff = Number(f.total) - Number(f.average);
    return {...f, diff: Math.abs(diff).toFixed(2), key: diff > 0 ? 'more' : 'less',
      over: (f.budgets ?? []).filter(b => Number(b.total) > Number(b.budget))
        .map(b => ({...b, key: Number(b.spent) > Number(b.budget) ? 'already-over' : 'over-on'}))};
  });
  /** Cost of the recurring payments which go on. */
  protected readonly cost = computed(() => {
    const month = monthlyCost(this.analysis().recurring ?? []);
    return {month: month.toFixed(2), year: (month * 12).toFixed(2)};
  });
  /** Payees the user said not to be recurring. */
  protected readonly ignored = computed(() => Object.entries(this.analysis().choices ?? {}).filter(([, choice]) => choice === 'none').map(([payee]) => payee).sort());
  protected readonly payees = computed(() => this.analysis().payees ?? []);
  protected readonly periods = computed(() => {
    this.langChange();
    return PERIODS.map(value => ({value, label: this.translate.instant(`spending.recurring.every-${value}`) as string}));
  });
  protected readonly budgets = computed(() => {
    this.langChange();
    return budgetHistory(this.options(), this.year()).map(row => ({...row,
      months: row.months.map(m => ({...m, label: monthLabel(m.month, this.translate.getCurrentLang() ?? 'en', {month: 'long', year: 'numeric'})}))}));
  });

  ngOnInit(): void {
    const now = new Date();
    // full months only: the current one is in the forecast
    this.spendingService.getSpending(addMonths(`${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`, -1), 12)
      .pipe(takeUntilDestroyed(this.destroyRef)).subscribe({next: s => this.year.set(s), error: () => this.failed.set(true)});
  }

  protected add(payee: string | null): void {
    if (payee) {
      this.choose(payee, 'auto');
    }
  }

  /** What the user says about a payee: "none", "auto" or a period (empty: back to the detection). */
  protected choose(payee: string | undefined, choice: string): void {
    this.saving.set(true);
    this.spendingService.setRecurringPayee({payee, choice}).pipe(finalize(() => {
      this.saving.set(false);
      this.picked.set(null);
    })).subscribe({
      next: () => this.changed.emit(),
      error: e => handleErrors(e, this.notificationService),
    });
  }

  protected label(id: string | undefined): string {
    return this.optionsById().get(id ?? '')?.label ?? this.translate.instant('spending.uncategorized');
  }

  protected icon(id: string | undefined): string {
    return this.optionsById().get(id ?? '')?.icon ?? '❔';
  }
}

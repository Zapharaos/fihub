import {Component, computed, inject, OnInit, signal} from '@angular/core';
import {toSignal} from '@angular/core/rxjs-interop';
import {RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, forkJoin, of} from 'rxjs';
import {Button} from 'primeng/button';
import {Tag} from 'primeng/tag';
import {AccountsService, ModelsAccount, ModelsGoalDetail, PortfolioService} from '@core/api';
import {LineChartComponent} from '@shared/components/charts/line-chart.component';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {PercentValuePipe} from '@shared/pipes/percent-value.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {ConfirmService} from '@shared/services/confirm.service';
import {NotificationService} from '@shared/services/notification.service';
import {LineInput, num} from '@shared/utils/portfolio-charts';
import {showGoalError} from './goal-errors';
import {GoalFormDialogComponent} from './goal-form-dialog.component';

const SEVERITIES = {reached: 'success', on_track: 'info', behind: 'warn', overdue: 'danger'} as const;

/** Amounts to reach by a day: progress, saving needed and projection in three scenarios, computed by the API. */
@Component({
  selector: 'app-goals',
  imports: [RouterLink, TranslatePipe, Button, Tag, LineChartComponent, ListSkeletonComponent, MoneyPipe, PercentValuePipe, UtcDatePipe, GoalFormDialogComponent],
  templateUrl: './goals.component.html',
})
export class GoalsComponent implements OnInit {
  private readonly portfolioService = inject(PortfolioService);
  private readonly accountsService = inject(AccountsService);
  private readonly confirmService = inject(ConfirmService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
  private readonly langChange = toSignal(this.translate.onLangChange);

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly goals = signal<ModelsGoalDetail[]>([]);
  protected readonly accounts = signal<ModelsAccount[]>([]);
  /** Goal of the open dialog (without id: a new one, undefined: closed). */
  protected readonly edited = signal<ModelsGoalDetail | undefined>(undefined);

  protected readonly lang = computed(() => {
    this.langChange();
    return this.translate.getCurrentLang() || 'en';
  });
  protected readonly views = computed(() => {
    this.lang();
    return this.goals().map(goal => ({
      goal, severity: goal.status && SEVERITIES[goal.status], progress: Math.min(100, Math.max(0, num(goal.progress))),
      monthly: goal.monthly ?? goal.suggested_monthly, accounts: this.accountNames(goal),
      dates: (goal.points ?? []).map(p => p.date ?? ''), lines: this.lines(goal),
    }));
  });

  ngOnInit(): void {
    this.load();
  }

  protected load(): void {
    forkJoin({
      goals: this.portfolioService.getGoals(),
      accounts: this.accountsService.listAccounts(true).pipe(catchError(() => of([] as ModelsAccount[]))),
    }).subscribe({
      next: r => {
        this.goals.set(r.goals.goals ?? []);
        this.accounts.set(r.accounts ?? []);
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
    this.edited.set(undefined);
    this.load();
  }

  protected delete(event: Event, goal: ModelsGoalDetail): void {
    this.confirmService.showDeleteConfirmation({
      event, message: 'goals.delete', messageParams: {name: goal.name},
      accept: () => this.portfolioService.deleteGoal(goal.id!).subscribe({
        next: () => this.load(),
        error: e => showGoalError(e, this.notificationService),
      }),
    });
  }

  /** The accounts which count towards a goal. */
  private accountNames(goal: ModelsGoalDetail): string {
    if (goal.all_accounts) {
      return this.translate.instant('goals.all-accounts');
    }
    const ids = goal.account_ids ?? [];
    return ids.length ? this.accounts().filter(a => ids.includes(a.id ?? '')).map(a => a.name).join(', ') : this.translate.instant('goals.no-account');
  }

  private lines(goal: ModelsGoalDetail): LineInput[] {
    const points = goal.points ?? [];
    const label = (key: string) => this.translate.instant(`goals.scenario.${key}`) as string;
    return [
      {key: 'optimistic', label: label('optimistic'), color: 'var(--p-emerald-500, #10b981)', values: points.map(p => num(p.optimistic))},
      {key: 'central', label: label('central'), color: 'var(--p-primary-500, #6366f1)', values: points.map(p => num(p.central))},
      {key: 'cautious', label: label('cautious'), color: 'var(--p-amber-500, #f59e0b)', values: points.map(p => num(p.cautious))},
      {key: 'target', label: label('target'), color: 'var(--p-surface-500, #64748b)', dashed: true, values: points.map(() => num(goal.target))},
    ];
  }
}

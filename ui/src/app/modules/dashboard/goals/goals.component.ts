import {Component, computed, inject, OnInit, signal} from '@angular/core';
import {toSignal} from '@angular/core/rxjs-interop';
import {RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, forkJoin, of} from 'rxjs';
import {Button} from 'primeng/button';
import {Tag} from 'primeng/tag';
import {AccountsService, ModelsAccount, ModelsGoalDetail, PortfolioService} from '@core/api';
import {BarChartComponent} from '@shared/components/charts/bar-chart.component';
import {LineChartComponent} from '@shared/components/charts/line-chart.component';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {PercentValuePipe} from '@shared/pipes/percent-value.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {ConfirmService} from '@shared/services/confirm.service';
import {NotificationService} from '@shared/services/notification.service';
import {BarInput, LineInput, num} from '@shared/utils/portfolio-charts';
import {showGoalError} from './goal-errors';
import {GoalFormDialogComponent} from './goal-form-dialog.component';

const SEVERITIES = {reached: 'success', on_track: 'info', behind: 'warn', overdue: 'danger', in_progress: 'secondary'} as const;
/** Saved, withdrawn. */
const BAR_COLORS = ['var(--p-primary-500, #6366f1)', 'var(--p-amber-500, #f59e0b)'];

/** Amounts to reach: what was saved each month, and when the average saving reaches the target. Computed by the API. */
@Component({
  selector: 'app-goals',
  imports: [RouterLink, TranslatePipe, Button, Tag, BarChartComponent, LineChartComponent, ListSkeletonComponent, MoneyPipe, PercentValuePipe, UtcDatePipe, GoalFormDialogComponent],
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
  protected readonly month: Intl.DateTimeFormatOptions = {month: 'long', year: 'numeric'};
  protected readonly barColors = BAR_COLORS;
  /** Accounts whose shares go over 100 %: their money counts more than once. */
  protected readonly overbooked = computed(() => this.accounts().map(account => ({
    name: account.name, share: this.goals().filter(g => g.all_accounts || g.account_ids?.includes(account.id ?? '')).reduce((sum, g) => sum + num(g.share), 0),
  })).filter(a => a.share > 100).map(a => a.name).join(', '));
  protected readonly views = computed(() => {
    this.lang();
    return this.goals().map(goal => ({
      goal, severity: goal.status && SEVERITIES[goal.status], progress: Math.min(100, Math.max(0, num(goal.progress))),
      accounts: this.accountNames(goal), bars: this.bars(goal),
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

  /** The history, then the average saving from the last known value. */
  private lines(goal: ModelsGoalDetail): LineInput[] {
    const points = goal.points ?? [];
    const last = points.filter(p => !p.projected).length - 1;
    const label = (key: string) => this.translate.instant(`goals.chart.${key}`) as string;
    const lines: LineInput[] = [{key: 'history', label: label('history'), color: BAR_COLORS[0], values: points.map(p => p.projected ? null : num(p.value))}];
    if (last < points.length - 1) {
      lines.push({key: 'projection', label: label('projection'), color: 'var(--p-primary-300, #a5b4fc)', dashed: true, values: points.map((p, i) => i < last ? null : num(p.value))});
    }
    return [...lines, {key: 'target', label: label('target'), color: 'var(--p-surface-500, #64748b)', dashed: true, values: points.map(() => num(goal.target))}];
  }

  private bars(goal: ModelsGoalDetail): BarInput[] {
    return (goal.months ?? []).map(m => ({label: m.month ?? '', parts: [Math.max(0, num(m.saved)), Math.max(0, -num(m.saved))]}));
  }
}

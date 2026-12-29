import {TestBed} from '@angular/core/testing';
import {of} from 'rxjs';
import {provideTranslateService} from '@ngx-translate/core';
import {AccountsService, ModelsGoalDetail, PortfolioService} from '@core/api';
import {ConfirmService} from '@shared/services/confirm.service';
import {NotificationService} from '@shared/services/notification.service';
import {toIsoDay} from '@shared/utils/date';
import {GoalFormDialogComponent} from './goal-form-dialog.component';
import {GoalsComponent} from './goals.component';

interface Page {
  overbooked: () => string;
  views: () => {accounts: string; progress: number; lines: {key: string; values: (number | null)[]}[]; bars: {parts: number[]}[]}[];
}

describe('goals', () => {
  const goal: ModelsGoalDetail = {id: 'g', name: 'House', kind: 'saving', currency: 'EUR', target: '1000', start_date: '2025-01-01', target_date: '2060-01-01', share: '60',
    all_accounts: false, account_ids: ['a'], status: 'reached', value: '1500', progress: '150',
    points: [{date: '2026-01-31', value: '1', projected: false}, {date: '2026-02-15', value: '2', projected: false}, {date: '2026-03-15', value: '3', projected: true}],
    months: [{month: '2026-01-01', saved: '5'}, {month: '2026-02-01', saved: '-4'}]};
  let goals: ModelsGoalDetail[];
  const portfolio = {getGoals: jest.fn(() => of({goals})), createGoal: jest.fn(() => of({})), updateGoal: jest.fn(() => of({}))};
  beforeEach(() => {
    jest.clearAllMocks();
    goals = [goal];
    TestBed.configureTestingModule({
      providers: [provideTranslateService(), {provide: PortfolioService, useValue: portfolio}, {provide: NotificationService, useValue: {}},
        {provide: ConfirmService, useValue: {}}, {provide: AccountsService, useValue: {listAccounts: () => of([{id: 'a', name: 'PEA'}, {id: 'b', name: 'CTO'}])}}],
    }).overrideComponent(GoalFormDialogComponent, {set: {template: '', imports: []}}).overrideComponent(GoalsComponent, {set: {template: '', imports: []}});
  });

  function dialog(value: ModelsGoalDetail) {
    const fixture = TestBed.createComponent(GoalFormDialogComponent);
    fixture.componentRef.setInput('goal', value);
    fixture.componentRef.setInput('accounts', []);
    fixture.detectChanges();
    return fixture.componentInstance;
  }

  function page(): Page {
    const fixture = TestBed.createComponent(GoalsComponent);
    fixture.detectChanges();
    return fixture.componentInstance as unknown as Page;
  }

  it('should send back an edited goal unchanged, without its figures', () => {
    dialog(goal).submit();
    expect(portfolio.updateGoal).toHaveBeenCalledWith('g', {name: 'House', kind: 'saving', currency: 'EUR', target: '1000', start_date: '2025-01-01',
      target_date: '2060-01-01', share: '60', all_accounts: false, account_ids: ['a']});
  });

  it('should create a goal followed from today on every account, without target date', () => {
    const form = dialog({});
    form.form.patchValue({name: 'House', target: '100 000'});
    form.submit();
    expect(portfolio.createGoal).toHaveBeenCalledWith({name: 'House', kind: 'value', currency: 'EUR', target: '100000', start_date: toIsoDay(new Date()),
      target_date: undefined, share: '100', all_accounts: true, account_ids: []});
  });

  it('should not turn a goal without account left into one on every account', () => {
    dialog({...goal, account_ids: []}).submit();
    expect(portfolio.updateGoal).not.toHaveBeenCalled();
  });

  it('should continue the history with the projection, and tell the withdrawals apart', () => {
    const [view] = page().views();
    expect(view).toMatchObject({accounts: 'PEA', progress: 100});
    expect(view.lines.map(l => [l.key, l.values])).toEqual([['history', [1, 2, null]], ['projection', [null, 2, 3]], ['target', [1000, 1000, 1000]]]);
    expect(view.bars.map(b => b.parts)).toEqual([[5, 0], [0, 4]]);
  });

  it('should warn about the accounts kept for more than 100 %', () => {
    goals = [goal, {...goal, share: '40', all_accounts: true}];
    expect(page().overbooked()).toBe('');
    goals = [goal, {...goal, share: '40.5', all_accounts: true}];
    expect(page().overbooked()).toBe('PEA');
  });
});

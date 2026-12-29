import {TestBed} from '@angular/core/testing';
import {of} from 'rxjs';
import {provideTranslateService} from '@ngx-translate/core';
import {AccountsService, ModelsGoalDetail, PortfolioService} from '@core/api';
import {ConfirmService} from '@shared/services/confirm.service';
import {NotificationService} from '@shared/services/notification.service';
import {GoalFormDialogComponent} from './goal-form-dialog.component';
import {GoalsComponent} from './goals.component';

describe('goals', () => {
  const goal: ModelsGoalDetail = {id: 'g', name: 'House', currency: 'EUR', target: '1000', target_date: '2060-01-01', monthly: undefined, return_rate: '3.5',
    inflation: '2', all_accounts: false, account_ids: ['a'], status: 'behind', value: '1500', progress: '150', suggested_monthly: '10', required_monthly: '20',
    points: [{date: '2026-01-01', cautious: '1', central: '2', optimistic: '3'}]};
  const portfolio = {getGoals: jest.fn(() => of({goals: [goal]})), createGoal: jest.fn(() => of({})), updateGoal: jest.fn(() => of({}))};
  beforeEach(() => {
    jest.clearAllMocks();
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

  it('should send back an edited goal unchanged, without its figures', () => {
    dialog(goal).submit();
    expect(portfolio.updateGoal).toHaveBeenCalledWith('g', {name: 'House', currency: 'EUR', target: '1000', target_date: '2060-01-01', monthly: undefined,
      return_rate: '3.5', inflation: '2', all_accounts: false, account_ids: ['a']});
  });

  it('should create a goal on every account with neutral assumptions', () => {
    const form = dialog({});
    form.form.patchValue({name: 'House', target: '100 000', target_date: new Date(2050, 0, 1), monthly: '250,5'});
    form.submit();
    expect(portfolio.createGoal).toHaveBeenCalledWith({name: 'House', currency: 'EUR', target: '100000', target_date: '2050-01-01', monthly: '250.5',
      return_rate: '4', inflation: '2', all_accounts: true, account_ids: []});
  });

  it('should not turn a goal without account left into one on every account', () => {
    dialog({...goal, account_ids: []}).submit();
    expect(portfolio.updateGoal).not.toHaveBeenCalled();
  });

  it('should show the suggested saving, the accounts and a full bar once reached', () => {
    const fixture = TestBed.createComponent(GoalsComponent);
    fixture.detectChanges();
    const [view] = (fixture.componentInstance as unknown as {views: () => {monthly: string; accounts: string; progress: number; lines: {values: number[]}[]}[]}).views();
    expect(view).toMatchObject({monthly: '10', accounts: 'PEA', progress: 100});
    expect(view.lines.map(l => l.values[0])).toEqual([3, 2, 1, 1000]);
  });
});

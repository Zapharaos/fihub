import {TestBed} from '@angular/core/testing';
import {ActivatedRoute, convertToParamMap, Router} from '@angular/router';
import {TranslateService} from '@ngx-translate/core';
import {of} from 'rxjs';
import {SpendingService} from '@core/api';
import {AuthService} from '@core/services/auth.service';
import {ConfirmService} from '@shared/services/confirm.service';
import {NotificationService} from '@shared/services/notification.service';
import {SpendingCategoriesComponent} from './spending-categories.component';

describe('SpendingCategoriesComponent', () => {
  it('writes a suggested amount on the current month, not on the one just added before it', () => {
    TestBed.configureTestingModule({
      providers: [
        ...[SpendingService, AuthService, ConfirmService, NotificationService, Router].map(provide => ({provide, useValue: {}})),
        {provide: TranslateService, useValue: {instant: (key: string) => key, onLangChange: of()}},
        {provide: ActivatedRoute, useValue: {snapshot: {queryParamMap: convertToParamMap({})}}},
      ],
    });
    const component = TestBed.runInInjectionContext(() => new SpendingCategoriesComponent()) as unknown as {
      budgets: {from: Date; amount: number | null}[]; today: Date; addBudget: () => void; useAmount: (amount: number) => void;
    };
    component.useAmount(100);
    expect(component.budgets.map(b => b.amount)).toEqual([100]);
    component.addBudget(); // the current month is taken: the one before
    component.useAmount(250);
    expect(component.budgets.map(b => b.amount)).toEqual([null, 250]);
    expect(component.budgets[1].from.getMonth()).toBe(component.today.getMonth());
  });
});

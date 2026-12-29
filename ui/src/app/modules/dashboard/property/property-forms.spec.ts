import {TestBed} from '@angular/core/testing';
import {of} from 'rxjs';
import {provideTranslateService} from '@ngx-translate/core';
import {PortfolioService} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {LoanFormDialogComponent} from './loan-form-dialog.component';
import {PropertyFormDialogComponent} from './property-form-dialog.component';

describe('property and loan forms', () => {
  const portfolio = {updateProperty: jest.fn(() => of({})), createLoan: jest.fn(() => of({})), updateLoan: jest.fn(() => of({}))};
  beforeEach(() => TestBed.configureTestingModule({
    providers: [provideTranslateService(), {provide: PortfolioService, useValue: portfolio}, {provide: NotificationService, useValue: {}}],
  }).overrideComponent(PropertyFormDialogComponent, {set: {template: '', imports: []}})
    .overrideComponent(LoanFormDialogComponent, {set: {template: '', imports: []}}));

  it('should send back an edited property unchanged, and refuse a share above 100 %', () => {
    const fixture = TestBed.createComponent(PropertyFormDialogComponent);
    fixture.componentRef.setInput('property', {id: 'p', name: 'Flat', currency: 'EUR', purchased_on: '2020-06-15', purchase_price: '200000', fees: '0',
      share: '50', valuations: [{date: '2022-01-01', value: '210000'}, {date: '2024-01-01', value: '220000.5'}]});
    fixture.detectChanges();
    const form = fixture.componentInstance;
    form.submit();
    expect(portfolio.updateProperty).toHaveBeenCalledWith('p', {name: 'Flat', currency: 'EUR', purchased_on: '2020-06-15', purchase_price: '200000',
      fees: '0', share: '50', sold_on: undefined, valuations: [{date: '2024-01-01', value: '220000.5'}, {date: '2022-01-01', value: '210000'}]});

    portfolio.updateProperty.mockClear();
    form.form.patchValue({share: '120'});
    form.submit();
    expect(portfolio.updateProperty).not.toHaveBeenCalled();
  });

  it('should prefill a new loan from its property and leave the payment to compute', () => {
    const fixture = TestBed.createComponent(LoanFormDialogComponent);
    fixture.componentRef.setInput('loan', {});
    fixture.componentRef.setInput('properties', [{id: 'p', name: 'Flat', share: '50', currency: 'CHF', purchased_on: '2020-06-15'}]);
    fixture.detectChanges();
    const form = fixture.componentInstance;
    form.form.patchValue({name: 'Mortgage', property_id: 'p', amount: '180 000', rate: '1,45', months: '240'});
    (form as unknown as {onProperty: (id: string) => void}).onProperty('p');
    form.submit();
    expect(portfolio.createLoan).toHaveBeenCalledWith({name: 'Mortgage', property_id: 'p', currency: 'CHF', amount: '180000', rate: '1.45',
      started_on: '2020-06-15', months: 240, payment: undefined, insurance: '0', share: '50', closed_on: undefined, changes: []});
  });

  it('should send back the changes of a loan unchanged, and refuse an empty one', () => {
    const changes = [{date: '2024-01-01', repaid: '0', rate: '1.1', payment: undefined, keep_payment: false},
      {date: '2022-01-01', repaid: '10000', rate: undefined, payment: undefined, keep_payment: true}];
    const loan = {name: 'Mortgage', property_id: undefined, currency: 'EUR', amount: '180000', rate: '1.45', started_on: '2020-06-15', months: 240,
      payment: undefined, insurance: '0', share: '50', closed_on: undefined};
    const fixture = TestBed.createComponent(LoanFormDialogComponent);
    fixture.componentRef.setInput('loan', {id: 'l', ...loan, changes: [...changes].reverse()});
    fixture.detectChanges();
    const form = fixture.componentInstance;
    form.submit();
    expect(portfolio.updateLoan).toHaveBeenCalledWith('l', {...loan, changes});

    portfolio.updateLoan.mockClear();
    (form as unknown as {addChange: () => void}).addChange();
    form.submit();
    expect(portfolio.updateLoan).not.toHaveBeenCalled();
  });
});

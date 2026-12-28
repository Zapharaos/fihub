import {TestBed} from '@angular/core/testing';
import {provideRouter} from '@angular/router';
import {provideTranslateService} from '@ngx-translate/core';
import {of} from 'rxjs';
import {ExportService, PortfolioService} from '@core/api';
import {AuthService} from '@core/services/auth.service';
import {NotificationService} from '@shared/services/notification.service';
import {TaxReportComponent} from './report.component';

describe('TaxReportComponent', () => {
  const render = (foreign_accounts: object[], admin = false): HTMLElement => {
    TestBed.configureTestingModule({
      imports: [TaxReportComponent],
      providers: [
        provideRouter([]), provideTranslateService(),
        {provide: PortfolioService, useValue: {getPortfolioTaxReport: () => of({year: 2024, currency: 'EUR', foreign_accounts})}},
        {provide: ExportService, useValue: {}},
        {provide: NotificationService, useValue: {}},
        {provide: AuthService, useValue: {currentUserHasPermission: () => admin, user: () => undefined}},
      ],
    });
    const fixture = TestBed.createComponent(TaxReportComponent);
    fixture.detectChanges();
    return fixture.nativeElement;
  };
  const unknown = {account_id: 'a1', name: 'Livret', type: 'bank', kind: 'bank', institution: 'Bank', country: '', missing: ['country']};
  const complete = {account_id: 'a2', name: 'TR', type: 'cto', kind: 'bank', institution: 'Trade Republic Bank GmbH', country: 'DE', number: 'DE89', missing: []};

  it('links an incomplete foreign account, and does not offer to export accounts of unknown country only', () => {
    const el = render([unknown]);
    expect(el.querySelector('a[href="/dashboard/accounts/a1"]')?.textContent).toContain('tax.foreign.missing.country');
    expect(el.querySelector('a[href="/dashboard/admin/brokers"]')).toBeNull();
    expect(el.textContent).not.toContain('tax.foreign.export');
  });

  it('links the brokers for an administrator and exports the complete accounts', () => {
    const el = render([unknown, complete], true);
    expect(el.querySelector('a[href="/dashboard/admin/brokers"]')).not.toBeNull();
    expect(el.textContent).toContain('Trade Republic Bank GmbH');
    expect(el.textContent).toContain('tax.foreign.export');
    expect(el.querySelector('a[href="/dashboard/accounts/a2"]')).toBeNull();
  });

  it('does not link to the account the fields that only the broker holds', () => {
    const el = render([{...complete, missing: ['address', 'opened_at']}]);
    const links = Array.from(el.querySelectorAll('a[href="/dashboard/accounts/a2"]')).map(a => a.textContent);
    expect(links).toEqual(['tax.foreign.missing.opened_at']);
    expect(el.textContent).toContain('tax.foreign.missing.address');
  });
});

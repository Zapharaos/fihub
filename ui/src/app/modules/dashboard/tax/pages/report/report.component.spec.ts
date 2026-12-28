import {TestBed} from '@angular/core/testing';
import {provideRouter} from '@angular/router';
import {provideTranslateService} from '@ngx-translate/core';
import {of} from 'rxjs';
import {ExportService, PortfolioService} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {TaxReportComponent} from './report.component';

describe('TaxReportComponent', () => {
  const render = (foreign_accounts: object[]): HTMLElement => {
    TestBed.configureTestingModule({
      imports: [TaxReportComponent],
      providers: [
        provideRouter([]), provideTranslateService(),
        {provide: PortfolioService, useValue: {getPortfolioTaxReport: () => of({year: 2024, currency: 'EUR', foreign_accounts})}},
        {provide: ExportService, useValue: {}},
        {provide: NotificationService, useValue: {}},
      ],
    });
    const fixture = TestBed.createComponent(TaxReportComponent);
    fixture.detectChanges();
    return fixture.nativeElement;
  };
  const unknown = {account_id: 'a1', broker_id: 'b1', name: 'Livret', type: 'bank', kind: 'bank', institution: 'Bank', country: '', missing: ['country']};
  const complete = {account_id: 'a2', broker_id: 'b2', name: 'TR', type: 'cto', kind: 'bank', institution: 'Trade Republic Bank GmbH', country: 'DE', number: 'DE89', missing: []};

  it('links the missing country to the broker, and does not offer to export accounts of unknown country only', () => {
    const el = render([unknown]);
    expect(el.querySelector('a[href="/dashboard/brokers/b1?edit=1"]')?.textContent).toContain('tax.foreign.missing.country');
    expect(el.textContent).toContain('tax.foreign.incomplete');
    expect(el.textContent).not.toContain('tax.foreign.export');
  });

  it('exports the complete accounts', () => {
    const el = render([complete]);
    expect(el.textContent).toContain('Trade Republic Bank GmbH');
    expect(el.textContent).toContain('tax.foreign.export');
    expect(el.textContent).not.toContain('tax.foreign.incomplete');
  });

  it('links each missing field to the page where it is filled in', () => {
    const el = render([{...complete, missing: ['address', 'opened_at']}]);
    const links = (href: string) => Array.from(el.querySelectorAll(`a[href="${href}"]`)).map(a => a.textContent);
    expect(links('/dashboard/brokers/b2?edit=1')).toEqual(['tax.foreign.missing.address']);
    expect(links('/dashboard/accounts/a2')).toEqual(['tax.foreign.missing.opened_at']);
  });
});

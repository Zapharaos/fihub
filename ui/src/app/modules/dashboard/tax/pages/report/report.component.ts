import {HttpResponse} from '@angular/common/http';
import {Component, computed, DOCUMENT, inject, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {RouterLink} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {finalize} from 'rxjs';
import {Button} from 'primeng/button';
import {Message} from 'primeng/message';
import {ProgressBar} from 'primeng/progressbar';
import {Select} from 'primeng/select';
import {TableModule} from 'primeng/table';
import {Tag} from 'primeng/tag';
import {ExportService, ModelsPortfolioTaxReport, PortfolioService} from '@core/api';
import {exportFilename} from '@modules/dashboard/transactions/utils/transaction-export';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {PermissionDirective} from '@shared/directives/permission.directive';
import {DecimalAmountPipe} from '@shared/pipes/decimal-amount.pipe';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {NotificationService} from '@shared/services/notification.service';
import {accountTypeLabel} from '@shared/utils/accounts';
import {countryName} from '@shared/utils/country';
import {handleErrors} from '@shared/utils/errors';
import {ceilingProgress, signClass} from '@shared/utils/portfolio';

/** Tax years offered: the last 10 years, the previous one selected (the one being declared). */
export function taxYears(now = new Date(), count = 10): number[] {
  return Array.from({length: count}, (_, i) => now.getFullYear() - i);
}

/** Missing fields of a foreign account that an administrator fills in on the broker. */
const BROKER_FIELDS = ['country', 'legal_name', 'address', 'website'];

/** Tax helper: crypto (2086), securities of the CTO (2074), wrapper (PEA, life insurance, PER) milestones and foreign accounts (3916). */
@Component({
  selector: 'app-tax-report',
  imports: [FormsModule, RouterLink, TranslatePipe, Button, Message, ProgressBar, Select, TableModule, Tag, ListSkeletonComponent, PermissionDirective, DecimalAmountPipe, MoneyPipe, UtcDatePipe],
  templateUrl: './report.component.html',
})
export class TaxReportComponent implements OnInit {
  protected readonly signClass = signClass;
  protected readonly ceilingProgress = ceilingProgress;
  protected readonly accountTypeLabel = accountTypeLabel;
  protected readonly years = taxYears();

  protected year = new Date().getFullYear() - 1;
  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly report = signal<ModelsPortfolioTaxReport | undefined>(undefined);

  protected readonly exporting = signal(false);
  /** The export leaves out the accounts whose country is unknown. */
  protected readonly exportable = computed(() => (this.report()?.foreign_accounts ?? []).some(a => a.country));
  protected readonly brokerIncomplete = computed(() =>
    (this.report()?.foreign_accounts ?? []).some(a => a.missing?.some(field => BROKER_FIELDS.includes(field))));
  private readonly document = inject(DOCUMENT);

  constructor(
    private portfolioService: PortfolioService,
    private exportService: ExportService,
    private notificationService: NotificationService,
    private translateService: TranslateService,
  ) {}

  ngOnInit(): void {
    this.load();
  }

  protected onYearChange(year: number): void {
    this.year = year;
    this.load();
  }

  /** The country can also be set on the account, the other broker fields cannot. */
  protected brokerOnly(field: string): boolean {
    return field !== 'country' && BROKER_FIELDS.includes(field);
  }

  protected countryLabel(code: string): string {
    return countryName(code, this.translateService.getCurrentLang() || 'en');
  }

  protected exportForeignAccounts(): void {
    this.exporting.set(true);
    this.exportService.exportForeignAccounts('csv', this.year, this.translateService.getCurrentLang() || undefined, 'response', false,
      {httpHeaderAccept: 'text/csv'}).pipe(finalize(() => this.exporting.set(false))).subscribe({
      next: (response: HttpResponse<Blob>) => {
        const url = URL.createObjectURL(response.body!);
        const link = this.document.createElement('a');
        link.href = url;
        link.download = exportFilename(response.headers.get('Content-Disposition'), 'csv', undefined, 'foreign-accounts');
        link.click();
        URL.revokeObjectURL(url);
      },
      error: error => handleErrors(error, this.notificationService),
    });
  }

  protected load(): void {
    this.loading.set(true);
    this.failed.set(false);
    this.portfolioService.getPortfolioTaxReport(this.year).subscribe({
      next: r => {
        this.report.set(r);
        this.loading.set(false);
      },
      error: () => {
        this.report.set(undefined);
        this.failed.set(true);
        this.loading.set(false);
      },
    });
  }
}

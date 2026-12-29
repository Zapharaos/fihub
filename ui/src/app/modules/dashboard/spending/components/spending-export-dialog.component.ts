import {HttpResponse} from '@angular/common/http';
import {Component, DOCUMENT, inject, input, model, signal} from '@angular/core';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {finalize} from 'rxjs';
import {Dialog} from 'primeng/dialog';
import {ExportService} from '@core/api';
import {exportFilename} from '@modules/dashboard/transactions/utils/transaction-export';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors} from '@shared/utils/errors';

type SpendingExportFormat = 'pdf' | 'xlsx' | 'csv';

/** Export of the displayed period: each file is named after what it is for, a click downloads it. The API offers more formats. */
@Component({
  selector: 'app-spending-export-dialog',
  imports: [TranslatePipe, Dialog],
  template: `
    <p-dialog appendTo="body" [(visible)]="visible" [modal]="true" [draggable]="false" [dismissableMask]="true" [style]="{width: '28rem'}" [breakpoints]="{'640px': '95vw'}"
              [header]="'spending.export-title' | translate: {period: period()}">
      <div class="flex flex-col gap-2">
        @for (choice of choices; track choice.format) {
          <button type="button" (click)="export(choice.format)" [disabled]="!!exporting()"
                  class="flex items-center gap-3 p-3 text-left rounded-lg border border-surface-200 dark:border-surface-700 bg-transparent transition-colors enabled:cursor-pointer enabled:hover:border-primary-500 enabled:hover:bg-primary-500/5 disabled:opacity-60">
            <i class="pi {{ choice.icon }} !text-xl text-surface-500" aria-hidden="true"></i>
            <span class="flex flex-col flex-1 min-w-0">
              <span class="text-sm font-medium">{{ 'spending.export-name.' + choice.format | translate }}</span>
              <span class="text-xs text-surface-500">{{ 'spending.export-hint.' + choice.format | translate }}</span>
            </span>
            <i class="pi {{ exporting() === choice.format ? 'pi-spin pi-spinner' : 'pi-download' }} text-surface-500" aria-hidden="true"></i>
          </button>
        }
      </div>
    </p-dialog>
  `,
})
export class SpendingExportDialogComponent {
  private readonly exportService = inject(ExportService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
  private readonly document = inject(DOCUMENT);

  readonly visible = model(false);
  /** Name of the period. */
  readonly period = input('');
  /** Last month of the period, and their number. */
  readonly month = input.required<string>();
  readonly months = input.required<number>();
  /** Last month of the period it is compared with (default: the average). */
  readonly compared = input<string>();
  /** File being made. */
  protected readonly exporting = signal<SpendingExportFormat | undefined>(undefined);

  protected readonly choices: {format: SpendingExportFormat; icon: string}[] = [
    {format: 'pdf', icon: 'pi-file-pdf'}, {format: 'xlsx', icon: 'pi-file-excel'}, {format: 'csv', icon: 'pi-list'}];

  protected export(format: SpendingExportFormat): void {
    this.exporting.set(format);
    this.exportService.exportSpending(format, this.month(), this.months(), this.compared(), this.translate.getCurrentLang() ?? 'en', 'response').pipe(finalize(() => this.exporting.set(undefined))).subscribe({
      next: (response: HttpResponse<Blob>) => {
        const url = URL.createObjectURL(response.body!);
        const link = this.document.createElement('a');
        link.href = url;
        link.download = exportFilename(response.headers.get('Content-Disposition'), format, undefined, 'spending');
        link.click();
        URL.revokeObjectURL(url);
        this.visible.set(false);
      },
      error: e => e.status === 501 ? this.notificationService.showToastError('spending.errors.export-pdf-unavailable') : handleErrors(e, this.notificationService),
    });
  }
}

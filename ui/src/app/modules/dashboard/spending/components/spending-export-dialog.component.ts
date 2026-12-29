import {Component, input, model, output} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {Button} from 'primeng/button';
import {Dialog} from 'primeng/dialog';
import {ToggleSwitch} from 'primeng/toggleswitch';
import {ExportFormat} from '@modules/dashboard/transactions/utils/transaction-export';

/** The reports are made by the page, the data files by the API. */
export type SpendingExportFormat = ExportFormat | 'pdf' | 'html';

/** Format of the export of the displayed period: a report to read, or data for another tool. */
@Component({
  selector: 'app-spending-export-dialog',
  imports: [FormsModule, TranslatePipe, Button, Dialog, ToggleSwitch],
  template: `
    <p-dialog appendTo="body" [(visible)]="visible" [modal]="true" [draggable]="false" [dismissableMask]="true" [style]="{width: '34rem'}" [breakpoints]="{'640px': '95vw'}"
              [header]="'spending.export-title' | translate: {period: period()}">
      <div class="flex flex-col gap-6">
        @for (group of groups; track group.key) {
          <section class="flex flex-col gap-3">
            <span class="text-xs font-medium uppercase tracking-wide text-surface-500">{{ 'spending.export-' + group.key | translate }}</span>
            <div class="grid grid-cols-1 gap-2" [class]="group.formats.length === 2 ? 'sm:grid-cols-2' : 'sm:grid-cols-3'">
              @for (f of group.formats; track f) {
                <button type="button" (click)="format = f" [attr.aria-pressed]="format === f" class="text-left rounded-lg border p-3 bg-transparent cursor-pointer transition-colors flex flex-col gap-0.5"
                        [class]="format === f ? 'border-primary-500 bg-primary-500/5' : 'border-surface-200 dark:border-surface-700 hover:border-surface-400'">
                  <span class="text-sm font-medium">{{ names[f] }}</span>
                  <span class="text-xs text-surface-500">{{ 'spending.export-hint.' + f | translate }}</span>
                </button>
              }
            </div>
            @if (group.key === 'report' && group.formats.includes(format)) {
              <div class="flex items-center gap-2 text-sm">
                <p-toggleswitch inputId="export-payments" [(ngModel)]="payments" />
                <label for="export-payments">{{ 'spending.export-payments' | translate }}</label>
              </div>
            }
          </section>
        }
      </div>
      <ng-template #footer>
        <p-button severity="secondary" [text]="true" [label]="'actions.cancel' | translate" (onClick)="visible.set(false)" />
        <p-button [icon]="format === 'pdf' ? 'pi pi-print' : 'pi pi-download'" [loading]="exporting()"
                  [label]="(format === 'pdf' ? 'spending.export-print' : 'transactions.export.download') | translate" (onClick)="export.emit({format, payments})" />
      </ng-template>
    </p-dialog>
  `,
})
export class SpendingExportDialogComponent {
  readonly visible = model(false);
  readonly period = input('');
  readonly exporting = input(false);
  readonly export = output<{format: SpendingExportFormat; payments: boolean}>();

  protected readonly groups: {key: string; formats: SpendingExportFormat[]}[] = [{key: 'report', formats: ['pdf', 'html']}, {key: 'data', formats: ['xlsx', 'csv', 'json']}];
  protected readonly names: Record<SpendingExportFormat, string> = {pdf: 'PDF', html: 'HTML', xlsx: 'Excel', csv: 'CSV', json: 'JSON'};
  protected format: SpendingExportFormat = 'pdf';
  /** Lists the payments at the end of the report. */
  protected payments = true;
}

import {Component, input, model, output} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {Button} from 'primeng/button';
import {Dialog} from 'primeng/dialog';
import {ToggleSwitch} from 'primeng/toggleswitch';

export type SpendingExportFormat = 'pdf' | 'xlsx' | 'csv';

/** Export of the displayed period: one choice, named after what the file is for. The API offers more formats. */
@Component({
  selector: 'app-spending-export-dialog',
  imports: [FormsModule, TranslatePipe, Button, Dialog, ToggleSwitch],
  template: `
    <p-dialog appendTo="body" [(visible)]="visible" [modal]="true" [draggable]="false" [dismissableMask]="true" [style]="{width: '28rem'}" [breakpoints]="{'640px': '95vw'}"
              [header]="'spending.export-title' | translate: {period: period()}">
      <div class="flex flex-col gap-2" role="radiogroup" [attr.aria-label]="'spending.export' | translate">
        @for (choice of choices; track choice.format) {
          <div class="rounded-lg border transition-colors" [class]="format === choice.format ? 'border-primary-500 bg-primary-500/5' : 'border-surface-200 dark:border-surface-700 hover:border-surface-400'">
            <label class="relative flex items-center gap-3 p-3 cursor-pointer">
              <input type="radio" name="export-format" class="sr-only peer" [value]="choice.format" [(ngModel)]="format" />
              <i class="pi {{ choice.icon }} !text-xl text-surface-500 rounded peer-focus-visible:outline-2 peer-focus-visible:outline-offset-4 peer-focus-visible:outline-primary-500" aria-hidden="true"></i>
              <span class="flex flex-col flex-1 min-w-0">
                <span class="text-sm font-medium">{{ 'spending.export-name.' + choice.format | translate }}</span>
                <span class="text-xs text-surface-500">{{ 'spending.export-hint.' + choice.format | translate }}</span>
              </span>
              @if (format === choice.format) { <i class="pi pi-check text-primary-500" aria-hidden="true"></i> }
            </label>
            @if (choice.format === 'pdf' && format === 'pdf') {
              <div class="flex items-center gap-2 text-sm px-3 pb-3 pl-11">
                <p-toggleswitch inputId="export-payments" [(ngModel)]="payments" />
                <label for="export-payments">{{ 'spending.export-payments' | translate }}</label>
              </div>
            }
          </div>
        }
      </div>
      <ng-template #footer>
        <p-button severity="secondary" [text]="true" [label]="'actions.cancel' | translate" (onClick)="visible.set(false)" />
        <p-button icon="pi pi-download" [loading]="exporting()" [label]="'transactions.export.download' | translate" (onClick)="export.emit({format, payments})" />
      </ng-template>
    </p-dialog>
  `,
})
export class SpendingExportDialogComponent {
  readonly visible = model(false);
  readonly period = input('');
  readonly exporting = input(false);
  readonly export = output<{format: SpendingExportFormat; payments: boolean}>();

  protected readonly choices: {format: SpendingExportFormat; icon: string}[] = [
    {format: 'pdf', icon: 'pi-file-pdf'}, {format: 'xlsx', icon: 'pi-file-excel'}, {format: 'csv', icon: 'pi-list'}];
  protected format: SpendingExportFormat = 'pdf';
  /** Lists the payments at the end of the report. */
  protected payments = true;
}

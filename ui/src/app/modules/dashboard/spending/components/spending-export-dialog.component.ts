import {Component, input, model, output} from '@angular/core';
import {TranslatePipe} from '@ngx-translate/core';
import {Dialog} from 'primeng/dialog';

export type SpendingExportFormat = 'pdf' | 'xlsx' | 'csv';

/** Export of the displayed period: each file is named after what it is for, a click downloads it. The API offers more formats. */
@Component({
  selector: 'app-spending-export-dialog',
  imports: [TranslatePipe, Dialog],
  template: `
    <p-dialog appendTo="body" [(visible)]="visible" [modal]="true" [draggable]="false" [dismissableMask]="true" [style]="{width: '28rem'}" [breakpoints]="{'640px': '95vw'}"
              [header]="'spending.export-title' | translate: {period: period()}">
      <div class="flex flex-col gap-2">
        @for (choice of choices; track choice.format) {
          <button type="button" (click)="export.emit(choice.format)" [disabled]="!!exporting()"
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
  readonly visible = model(false);
  readonly period = input('');
  /** File being made. */
  readonly exporting = input<SpendingExportFormat>();
  readonly export = output<SpendingExportFormat>();

  protected readonly choices: {format: SpendingExportFormat; icon: string}[] = [
    {format: 'pdf', icon: 'pi-file-pdf'}, {format: 'xlsx', icon: 'pi-file-excel'}, {format: 'csv', icon: 'pi-list'}];
}

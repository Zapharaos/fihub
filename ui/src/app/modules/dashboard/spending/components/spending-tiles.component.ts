import {Component, computed, input} from '@angular/core';
import {TranslatePipe} from '@ngx-translate/core';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {changeOf, difference, Figures} from '../spending-utils';

/** Income, spending, savings and investments of a period, with their changes from other ones. */
@Component({
  selector: 'app-spending-tiles',
  imports: [TranslatePipe, MoneyPipe],
  template: `
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3" data-testid="spending-tiles">
      @for (tile of tiles(); track tile.key) {
        <div class="kpi-tile">
          <span class="kpi-label">{{ 'spending.tile.' + tile.key | translate }}</span>
          <span class="kpi-value">{{ tile.amount | money: currency() }}</span>
          @if (tile.hint) { <span class="kpi-hint">{{ 'spending.saving-rate' | translate: {rate: tile.hint} }}</span> }
          @for (change of tile.changes; track change.label) {
            <span class="kpi-hint"><span class="amount ![font-family:inherit] font-medium" [class]="change.better === undefined ? '' : change.better ? 'text-green-700 dark:text-green-400' : 'text-red-600 dark:text-red-400'"
              >@if (change.percent) { {{ change.percent }} } @else { {{ change.sign }}{{ change.amount | money: currency() }} }</span> {{ 'spending.versus' | translate: {other: change.label} }}</span>
          }
        </div>
      }
    </div>
  `,
})
export class SpendingTilesComponent {
  readonly figures = input<Figures>();
  /** Periods the figures are compared with (left out without figures). */
  readonly references = input<{label: string; figures?: Figures}[]>([]);
  readonly currency = input<string>();

  /** `better` is undefined when a change is neither good nor bad. */
  protected readonly tiles = computed(() => {
    const now = this.figures();
    const saved = (f: Figures) => f.income - f.spending;
    const tile = (key: string, value: (f: Figures) => number, good: number, hint = '') => {
      const amount = now ? value(now) : 0;
      return {key, amount: amount.toFixed(2), hint, changes: this.references().flatMap(({label, figures: before}) => {
        if (!before) {
          return [];
        }
        const {diff} = difference(amount, value(before));
        return [{label, ...changeOf(amount, value(before)), better: diff * good === 0 ? undefined : diff * good > 0}];
      })};
    };
    const rate = now && now.income > 0 ? `${Math.round(saved(now) * 100 / now.income)} %` : '';
    return [tile('income', f => f.income, 1), tile('spending', f => f.spending, -1), tile('saved', saved, 1, rate), tile('invested', f => f.invested, 0)];
  });
}

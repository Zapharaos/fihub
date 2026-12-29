import {Component, computed, DestroyRef, inject, input, OnInit, signal} from '@angular/core';
import {takeUntilDestroyed, toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {MultiSelect} from 'primeng/multiselect';
import {SelectButton} from 'primeng/selectbutton';
import {ModelsSpending, SpendingService} from '@core/api';
import {LineChartComponent} from '@shared/components/charts/line-chart.component';
import {assignSlots, CategoryOption, incomeView, SERIES, yearlyAverages} from '../spending-utils';
import {CategoryIconComponent} from './category-icon.component';

/** Line of the whole spending, next to the ones of the categories. */
const TOTAL = 'total';
/** Lines displayed at first. */
const DEFAULT_LINES = 5;
/** Longest period of the API. */
const MAX_MONTHS = 240;

/** Spending, or income, of the picked categories over time, up to the whole history. */
@Component({
  selector: 'app-spending-evolution',
  imports: [FormsModule, TranslatePipe, MultiSelect, SelectButton, LineChartComponent, CategoryIconComponent],
  template: `
    <section class="section-card p-5 flex flex-col gap-4" data-testid="spending-evolution">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-col gap-1">
          <h2 class="text-sm font-semibold m-0">{{ text('evolution') | translate }}</h2>
          @if (span() === 'years') { <p class="text-sm text-surface-500 m-0">{{ 'spending.evolution-years' | translate }}</p> }
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <p-selectbutton size="small" [options]="kinds()" optionValue="value" optionLabel="label" [allowEmpty]="false" [ngModel]="income()" (ngModelChange)="show($event)" [ariaLabel]="'spending.kind' | translate" />
          <p-multiselect size="small" appendTo="body" class="w-56 max-w-full" [options]="choices()" optionLabel="label" optionValue="id" [filter]="true" filterBy="label" [showToggleAll]="false"
                         [selectionLimit]="limit" [maxSelectedLabels]="0" [selectedItemsLabel]="'spending.evolution-count' | translate: {count: picked().length}"
                         [ngModel]="picked()" (ngModelChange)="pick($event)" [placeholder]="'spending.chart-none' | translate" [ariaLabel]="'spending.chart-shown' | translate">
            <ng-template #item let-o><app-category-icon class="mr-2" [icon]="o.icon" />{{ o.label }}</ng-template>
          </p-multiselect>
          @if (spans().length > 1) {
            <p-selectbutton size="small" [options]="spans()" optionValue="value" optionLabel="label" [allowEmpty]="false" [ngModel]="span()" (ngModelChange)="span.set($event)"
                            [ariaLabel]="'spending.evolution-period' | translate" />
          }
        </div>
      </div>
      @if (failed()) {
        <p class="text-sm text-surface-500 m-0">{{ 'spending.error' | translate }}</p>
      } @else if (chart().lines.length) {
        <app-line-chart [dates]="chart().dates" [lines]="chart().lines" [hidden]="chart().hidden" (legendClick)="toggle($event)" [includeZero]="true" granularity="month" [locale]="lang()" [currency]="spending()?.currency"
                        [ariaLabel]="text('evolution') | translate" />
      } @else {
        <p class="h-48 m-0 flex items-center justify-center text-sm text-surface-500">{{ (spending() ? text('empty') : 'spending.loading') | translate }}</p>
      }
    </section>
  `,
})
export class SpendingEvolutionComponent implements OnInit {
  private readonly spendingService = inject(SpendingService);
  private readonly translate = inject(TranslateService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly langChange = toSignal(this.translate.onLangChange);

  /** Year of the first payment. */
  readonly firstYear = input.required<number>();
  readonly options = input.required<CategoryOption[]>();

  protected readonly limit = SERIES.length;
  protected readonly failed = signal(false);
  /** Shows the income instead of the spending. */
  protected readonly income = signal(false);
  protected readonly kinds = computed(() => {
    this.langChange();
    return [false, true].map(value => ({value, label: this.translate.instant(value ? 'spending.tile.income' : 'spending.tile.spending') as string}));
  });
  private readonly loaded = signal<ModelsSpending | undefined>(undefined);
  protected readonly spending = computed(() => {
    const s = this.loaded();
    return s && this.income() ? incomeView(s) : s;
  });
  protected readonly span = signal<'12' | '36' | 'years'>('12');
  /** Line of each color, which it keeps when others come and go: the legend. */
  private readonly slots = signal<string[]>([]);
  /** Displayed lines, from the list or the legend. */
  protected readonly picked = signal<string[]>([]);
  protected readonly spans = computed(() => {
    this.langChange();
    const years = new Date().getFullYear() - this.firstYear() + 1;
    return (years > 1 ? ['12', '36', 'years'] : ['12']).map(value => ({value, label: this.translate.instant(`spending.span-${value}`) as string}));
  });
  /** The total, then the categories with any spending. */
  protected readonly choices = computed(() => {
    this.langChange();
    const spent = new Set((this.spending()?.categories ?? []).map(c => c.category_id ?? ''));
    return [{id: TOTAL, label: this.translate.instant('spending.total') as string, icon: '∑'}, ...this.options().filter(o => spent.has(o.id)),
      ...(spent.has('') ? [{id: '', label: this.translate.instant(this.income() ? 'spending.other-income' : 'spending.uncategorized') as string, icon: this.income() ? '💰' : '❔'}] : [])];
  });
  protected readonly chart = computed(() => {
    const s = this.spending();
    const [months, totals] = [s?.months ?? [], s?.totals ?? []];
    const labels = new Map(this.choices().map(c => [c.id, c.label]));
    const yearly = this.span() === 'years';
    const recent = -Number(yearly ? 0 : this.span());
    const lines = this.slots().flatMap((id, i) => {
      const amounts = id === TOTAL ? totals : s?.categories?.find(c => (c.category_id ?? '') === id)?.amounts;
      return !amounts ? [] : [{key: id, label: labels.get(id) ?? '', color: SERIES[i],
        values: yearly ? yearlyAverages(months, amounts, totals).map(y => y.average) : amounts.slice(recent).map(Number)}];
    });
    return {lines, hidden: lines.map(l => !this.picked().includes(l.key)), dates: yearly ? yearlyAverages(months, totals, totals).map(y => y.year) : months.slice(recent)};
  });

  ngOnInit(): void {
    const now = new Date();
    const months = Math.min(MAX_MONTHS, Math.max(12, (now.getFullYear() - this.firstYear()) * 12 + now.getMonth() + 1));
    this.spendingService.getSpending(`${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`, months).pipe(takeUntilDestroyed(this.destroyRef)).subscribe({
      next: loaded => {
        this.loaded.set(loaded);
        this.show(false);
      },
      error: () => this.failed.set(true),
    });
  }

  /** Shows the spending or the income, its biggest categories first. */
  protected show(income: boolean): void {
    this.income.set(income);
    const total = (amounts?: string[]) => (amounts ?? []).slice(-12).reduce((sum, a) => sum + Number(a), 0);
    const biggest = [...this.spending()?.categories ?? []].sort((a, b) => total(b.amounts) - total(a.amounts)).slice(0, DEFAULT_LINES);
    this.slots.set([]);
    this.pick(biggest.map(c => c.category_id ?? ''));
  }

  protected pick(ids: string[] | null): void {
    this.slots.update(slots => assignSlots(slots, ids ?? []));
    this.picked.set(ids ?? []);
  }

  protected toggle(index: number): void {
    const {key} = this.chart().lines[index];
    const picked = this.picked();
    this.pick(picked.includes(key) ? picked.filter(id => id !== key) : [...picked, key]);
  }

  protected text(key: string): string {
    return `spending.${this.income() ? 'income.' : ''}${key}`;
  }

  protected lang(): string {
    return this.translate.getCurrentLang() ?? 'en';
  }
}

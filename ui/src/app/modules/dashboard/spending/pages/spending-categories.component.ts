import {Component, computed, inject, OnInit, signal} from '@angular/core';
import {toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {ActivatedRoute, Router} from '@angular/router';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {catchError, concatMap, finalize, forkJoin, Observable, of, tap} from 'rxjs';
import {Button, ButtonDirective} from 'primeng/button';
import {DatePicker} from 'primeng/datepicker';
import {Dialog} from 'primeng/dialog';
import {InputNumber} from 'primeng/inputnumber';
import {InputText} from 'primeng/inputtext';
import {Select} from 'primeng/select';
import {Tab, TabList, TabPanel, TabPanels, Tabs} from 'primeng/tabs';
import {ModelsSpending, ModelsSpendingBudget, ModelsSpendingCategory, ModelsSpendingRule, SpendingService} from '@core/api';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {AuthService} from '@core/services/auth.service';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {ConfirmService} from '@shared/services/confirm.service';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors, ResponseError} from '@shared/utils/errors';
import {addMonths, budgetAdvice, budgetSuggestion, CATEGORY_ICONS, CategoryOption, categoryOptions, CUSTOM_ICON, fileToIcon, groupedOptions, isImage} from '../spending-utils';
import {BackLinkDirective} from '@shared/directives/back-link.directive';
import {CategoryIconComponent} from '../components/category-icon.component';

/** Refusals explained by a message of their own (spending.errors.*). */
const REFUSALS = ['spending-category-exists', 'spending-rule-exists', 'spending-limit-exceeded'];

const TABS = ['spending', 'income', 'rules'];

/** Categories of the spending and of the income (add, rename, icon, budget, delete) and the rules assigning them. */
@Component({
  selector: 'app-spending-categories',
  imports: [FormsModule, BackLinkDirective, TranslatePipe, Button, ButtonDirective, DatePicker, Dialog, InputNumber, InputText, Select, Tab, TabList, TabPanel, TabPanels, Tabs, ListSkeletonComponent, CategoryIconComponent, MoneyPipe],
  templateUrl: './spending-categories.component.html',
})
export class SpendingCategoriesComponent implements OnInit {
  private readonly spendingService = inject(SpendingService);
  private readonly auth = inject(AuthService);
  private readonly confirmService = inject(ConfirmService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly langChange = toSignal(this.translate.onLangChange);

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly saving = signal(false);
  private readonly categories = signal<ModelsSpendingCategory[]>([]);
  /** Last 12 full months, for the suggested budgets (undefined: no suggestion). */
  private readonly year = signal<ModelsSpending | undefined>(undefined);
  protected readonly rules = signal<ModelsSpendingRule[]>([]);
  protected readonly options = computed(() => {
    this.langChange();
    return categoryOptions(this.categories(), this.translate);
  });
  protected readonly tab = signal(TABS.find(t => t === this.route.snapshot.queryParamMap.get('tab')) ?? TABS[0]);
  /** Categories of the tab. */
  protected readonly shown = computed(() => this.options().filter(o => !!o.income === (this.tab() === 'income')));
  protected readonly ruleOptions = computed(() => {
    this.langChange();
    return groupedOptions(this.options(), this.translate);
  });
  private readonly investmentsId = computed(() => this.categories().find(c => c.key === 'investments')?.id);

  protected readonly icons = CATEGORY_ICONS;
  /** Category of the dialog (without id: a new one, undefined: closed). */
  protected readonly editing = signal<CategoryOption | undefined>(undefined);
  /** The icons are displayed. */
  protected readonly picking = signal(false);
  protected name = '';
  protected icon = CUSTOM_ICON;
  /** Budgets of the edited category, the last one first: each one applies until the next one. */
  protected budgets: {from: Date | null; amount: number | null}[] = [];
  protected readonly today = new Date();
  /** Currency of the budgets. */
  protected readonly currency = computed(() => this.auth.user()?.analysis_currency ?? 'EUR');
  protected pattern = '';
  protected ruleCategory: string | null = null;
  /** Rule being edited. */
  protected readonly editingRule = signal<string | undefined>(undefined);
  protected editedPattern = '';
  protected editedRuleCategory: string | null = null;

  ngOnInit(): void {
    this.load();
    // the page does not wait for the suggestions, nor fail without them
    this.spendingService.getSpending(addMonths(this.monthOf(this.today), -1), 12).pipe(catchError(() => of(undefined))).subscribe(s => this.year.set(s));
  }

  protected load(): void {
    forkJoin({categories: this.spendingService.listSpendingCategories(), rules: this.spendingService.listSpendingRules()}).subscribe({
      next: r => {
        this.categories.set(r.categories);
        this.rules.set(r.rules);
        this.failed.set(false);
        this.loading.set(false);
      },
      error: () => {
        this.failed.set(true);
        this.loading.set(false);
      },
    });
  }

  protected option(id: string | undefined): CategoryOption | undefined {
    return this.options().find(o => o.id === id);
  }

  protected locale(): string {
    return this.translate.getCurrentLang() ?? 'en';
  }

  protected isInvestments(id: string): boolean {
    return id === this.investmentsId();
  }

  protected onTab(tab: string | number | undefined): void {
    this.tab.set(`${tab}`);
    void this.router.navigate([], {relativeTo: this.route, queryParams: {tab: tab === TABS[0] ? null : tab}, replaceUrl: true});
  }

  protected add(): void {
    this.edit({id: '', label: '', icon: CUSTOM_ICON, income: this.tab() === 'income'});
  }

  protected edit(category: CategoryOption): void {
    this.name = category.label;
    this.icon = category.icon;
    this.budgets = (category.budgets ?? []).map(b => ({from: new Date(`${b.month}-01T00:00:00`), amount: b.amount ? Number(b.amount) : null})).reverse();
    if (!this.budgets.length) {
      this.addBudget();
    }
    this.picking.set(false);
    this.editing.set(category);
  }

  /** Adds a budget from this month, or from the last month without one of its own. */
  protected addBudget(): void {
    const from = new Date(this.today.getFullYear(), this.today.getMonth(), 1);
    while (this.budgets.some(b => b.from && this.monthOf(b.from) === this.monthOf(from))) {
      from.setMonth(from.getMonth() - 1);
    }
    this.budgets = [{from, amount: null}, ...this.budgets];
  }

  protected suggestion(id: string) {
    return budgetSuggestion(this.year(), id);
  }

  /** Budget to suggest in the list: there is none, or it does not match the spending. */
  protected advice(category: CategoryOption) {
    const suggested = category.budget ? undefined : this.suggestion(category.id);
    return suggested ? {key: 'list', amount: suggested.average} : budgetAdvice(this.year(), category);
  }

  /** Fills the budget starting this month, added if needed: the past ones are kept. */
  protected useAmount(amount: number): void {
    const current = () => this.budgets.find(b => b.from && this.monthOf(b.from) === this.monthOf(this.today));
    if (!current()) {
      this.addBudget();
    }
    current()!.amount = amount;
  }

  protected removeBudget(index: number): void {
    this.budgets = this.budgets.filter((_, i) => i !== index);
  }

  /** Whether two budgets start in the same month, or one has no month. */
  protected budgetsInvalid(): boolean {
    return new Set(this.budgets.map(b => b.from && this.monthOf(b.from)).filter(m => m)).size < this.budgets.length;
  }

  private monthOf(date: Date): string {
    return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}`;
  }

  protected pickIcon(icon: string): void {
    this.icon = icon;
    this.picking.set(false);
  }

  protected async pickImage(input: HTMLInputElement): Promise<void> {
    const file = input.files?.[0];
    input.value = ''; // the same file can be picked again
    if (file) {
      try {
        this.pickIcon(await fileToIcon(file));
      } catch {
        this.notificationService.showToastError('spending.errors.image-invalid');
      }
    }
  }

  /** Accessible name of the button showing the icon. */
  protected iconLabel(icon: string): string {
    return `${this.translate.instant('spending.icon')} ${isImage(icon) ? '' : icon}`.trim();
  }

  protected submit(category: CategoryOption): void {
    if (!this.name.trim() || this.budgetsInvalid() || this.saving()) {
      return;
    }
    const budgets = this.budgets.map(b => ({month: this.monthOf(b.from!), amount: b.amount ? String(b.amount) : ''})).sort((a, b) => a.month.localeCompare(b.month));
    const summary = (list: ModelsSpendingBudget[]) => list.map(b => `${b.month} ${Number(b.amount)}`).join();
    const unchanged = summary(budgets.slice(Math.max(0, budgets.findIndex(b => b.amount)))) === summary(category.budgets ?? [])
      || !category.budgets?.length && budgets.every(b => !b.amount);
    this.save(this.saveCategory(category).pipe(
      concatMap(({id}) => unchanged ? of(null) : this.spendingService.setSpendingBudgets(id ?? '', budgets))),
      () => this.editing.set(undefined));
  }

  private saveCategory(category: CategoryOption): Observable<ModelsSpendingCategory> {
    if (!category.id) {
      return this.spendingService.createSpendingCategory({name: this.name, icon: this.icon, income: !!category.income}).pipe(tap(created => {
        // saving again after a refused budget must not create it twice
        this.categories.update(list => [...list, created]);
        this.editing.set(this.option(created.id));
      }));
    }
    // what was not changed is sent as stored: a default name stays translated
    const stored = this.categories().find(c => c.id === category.id);
    const name = this.name.trim() === category.label ? stored?.name : this.name;
    const icon = this.icon === category.icon ? stored?.icon : this.icon;
    return this.spendingService.updateSpendingCategory(category.id, {name, icon});
  }

  protected deleteCategory(event: Event, category: CategoryOption): void {
    this.confirmService.showDeleteConfirmation({
      event,
      message: 'spending.delete-category',
      messageParams: {name: category.label},
      accept: () => this.save(this.spendingService.deleteSpendingCategory(category.id), () => this.editing.set(undefined)),
    });
  }

  protected addRule(): void {
    if (this.pattern.trim() && this.ruleCategory) {
      this.save(this.spendingService.createSpendingRule({pattern: this.pattern, category_id: this.ruleCategory}), () => this.pattern = '');
    }
  }

  protected editRule(rule: ModelsSpendingRule): void {
    this.editedPattern = rule.pattern ?? '';
    this.editedRuleCategory = rule.category_id ?? null;
    this.editingRule.set(rule.id);
  }

  protected updateRule(rule: ModelsSpendingRule): void {
    if (this.editedPattern.trim() && this.editedRuleCategory) {
      this.save(this.spendingService.updateSpendingRule(rule.id ?? '', {pattern: this.editedPattern, category_id: this.editedRuleCategory}),
        () => this.editingRule.set(undefined));
    }
  }

  protected deleteRule(rule: ModelsSpendingRule): void {
    this.save(this.spendingService.deleteSpendingRule(rule.id ?? ''));
  }

  private save(request: Observable<unknown>, done?: () => void): void {
    this.saving.set(true);
    request.pipe(finalize(() => this.saving.set(false))).subscribe({
      next: () => {
        done?.();
        this.load();
      },
      error: (e: ResponseError) => {
        const code = e.error?.message ?? '';
        if (REFUSALS.includes(code)) {
          this.notificationService.showToastError(`spending.errors.${code}`);
        } else {
          handleErrors(e, this.notificationService);
        }
      },
    });
  }
}

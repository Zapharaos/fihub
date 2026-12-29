import {Component, computed, inject, OnInit, signal} from '@angular/core';
import {toSignal} from '@angular/core/rxjs-interop';
import {FormsModule} from '@angular/forms';
import {TranslatePipe, TranslateService} from '@ngx-translate/core';
import {concatMap, finalize, forkJoin, Observable, of, tap} from 'rxjs';
import {Button, ButtonDirective} from 'primeng/button';
import {DatePicker} from 'primeng/datepicker';
import {Dialog} from 'primeng/dialog';
import {InputNumber} from 'primeng/inputnumber';
import {InputText} from 'primeng/inputtext';
import {Select} from 'primeng/select';
import {ModelsSpendingCategory, ModelsSpendingRule, SpendingService} from '@core/api';
import {ListSkeletonComponent} from '@shared/components/list-skeleton/list-skeleton.component';
import {AuthService} from '@core/services/auth.service';
import {MoneyPipe} from '@shared/pipes/money.pipe';
import {ConfirmService} from '@shared/services/confirm.service';
import {NotificationService} from '@shared/services/notification.service';
import {handleErrors, ResponseError} from '@shared/utils/errors';
import {budgetAt, CATEGORY_ICONS, CategoryOption, categoryOptions, CUSTOM_ICON, fileToIcon, isImage, monthLabel} from '../spending-utils';
import {CategoryIconComponent} from '../components/category-icon.component';

/** Refusals explained by a message of their own (spending.errors.*). */
const REFUSALS = ['spending-category-exists', 'spending-rule-exists', 'spending-limit-exceeded'];

/** Spending categories (add, rename, icon, budget, delete) and the rules assigning them. */
@Component({
  selector: 'app-spending-categories',
  imports: [FormsModule, TranslatePipe, Button, ButtonDirective, DatePicker, Dialog, InputNumber, InputText, Select, ListSkeletonComponent, CategoryIconComponent, MoneyPipe],
  templateUrl: './spending-categories.component.html',
})
export class SpendingCategoriesComponent implements OnInit {
  private readonly spendingService = inject(SpendingService);
  private readonly auth = inject(AuthService);
  private readonly confirmService = inject(ConfirmService);
  private readonly notificationService = inject(NotificationService);
  private readonly translate = inject(TranslateService);
  private readonly langChange = toSignal(this.translate.onLangChange);

  protected readonly loading = signal(true);
  protected readonly failed = signal(false);
  protected readonly saving = signal(false);
  private readonly categories = signal<ModelsSpendingCategory[]>([]);
  protected readonly rules = signal<ModelsSpendingRule[]>([]);
  protected readonly options = computed(() => {
    this.langChange();
    return categoryOptions(this.categories(), this.translate);
  });
  private readonly investmentsId = computed(() => this.categories().find(c => c.key === 'investments')?.id);

  protected readonly icons = CATEGORY_ICONS;
  /** Category of the dialog (without id: a new one, undefined: closed). */
  protected readonly editing = signal<CategoryOption | undefined>(undefined);
  /** The icons are displayed. */
  protected readonly picking = signal(false);
  protected name = '';
  protected icon = CUSTOM_ICON;
  protected budget: number | null = null;
  /** First month of the edited budget: the months before keep theirs. */
  protected budgetFrom: Date | null = null;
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

  protected monthLabel(month: string | undefined): string {
    return monthLabel(month ?? '', this.locale(), {month: 'long', year: 'numeric'});
  }

  protected isInvestments(id: string): boolean {
    return id === this.investmentsId();
  }

  /** Opens the dialog, for a new category by default. */
  protected edit(category: CategoryOption = {id: '', label: '', icon: CUSTOM_ICON}): void {
    this.name = category.label;
    this.icon = category.icon;
    this.budget = category.budget ? Number(category.budget) : null;
    this.budgetFrom = this.today;
    this.picking.set(false);
    this.editing.set(category);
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
    if (!this.name.trim() || this.saving()) {
      return;
    }
    const amount = this.budget ? String(this.budget) : '';
    const from = this.budgetFrom ?? this.today;
    const month = `${from.getFullYear()}-${String(from.getMonth() + 1).padStart(2, '0')}`;
    this.save(this.saveCategory(category).pipe(
      concatMap(({id}) => amount === budgetAt(category.budgets, month) ? of(null) : this.spendingService.setSpendingBudget(id ?? '', {amount, month}))),
      () => this.editing.set(undefined));
  }

  private saveCategory(category: CategoryOption): Observable<ModelsSpendingCategory> {
    if (!category.id) {
      return this.spendingService.createSpendingCategory({name: this.name, icon: this.icon}).pipe(tap(created => {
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
      accept: () => this.save(this.spendingService.deleteSpendingCategory(category.id)),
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

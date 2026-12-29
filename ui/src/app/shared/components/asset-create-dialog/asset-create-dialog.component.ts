import {Component, EventEmitter, Input, Output} from '@angular/core';
import {AbstractControl, FormBuilder, FormGroup, ReactiveFormsModule, ValidationErrors, Validators} from "@angular/forms";
import {TranslatePipe} from "@ngx-translate/core";
import {AutoComplete, AutoCompleteCompleteEvent} from "primeng/autocomplete";
import {Dialog} from "primeng/dialog";
import {InputText} from "primeng/inputtext";
import {Select} from "primeng/select";
import {Button} from "primeng/button";
import {Message} from "primeng/message";
import {finalize} from "rxjs";
import {AssetsService, HandlersAssetConflictResponse, ModelsAsset, ModelsAssetInput, ModelsAssetType} from "@core/api";
import {
  ASSET_SEARCH_MIN_LENGTH, AssetOption, AssetOptionGroup, buildQuoteOptionGroups, normalizePriceCoefficient, quoteToPriceMapping
} from "@shared/utils/asset-search";
import {isinValidator} from "@shared/validators/decimal";
import {NotificationService} from "@shared/services/notification.service";
import {handleErrors, ResponseError} from "@shared/utils/errors";

/** An asset following a quote needs the quote (picked in the list) and its coefficient. */
function followedQuoteValidator(form: AbstractControl): ValidationErrors | null {
  const quote = form.get('quote')?.value;
  if (!quote) {
    return null;
  }
  if (typeof quote !== 'object') {
    return {quote: true};
  }
  return normalizePriceCoefficient(form.get('coefficient')?.value) === null ? {coefficient: true} : null;
}

/**
 * Dialog to create a new asset (symbol, name, type, optional ISIN). An unlisted asset can follow the quote of a listed
 * one, multiplied by a coefficient.
 * Emits the created asset (or the existing one if the API reports a duplicate with the asset in the body).
 */
@Component({
  selector: 'app-asset-create-dialog',
  imports: [ReactiveFormsModule, TranslatePipe, Dialog, InputText, Select, Button, Message, AutoComplete],
  templateUrl: './asset-create-dialog.component.html',
})
export class AssetCreateDialogComponent {

  @Input() visible = false;
  @Output() visibleChange = new EventEmitter<boolean>();
  @Output() created = new EventEmitter<ModelsAsset>();

  protected readonly assetTypes = Object.values(ModelsAssetType);
  quoteGroups: AssetOptionGroup[] = [];
  protected readonly quoteLabel = (option: AssetOption | null): string => option ? `${option.symbol} · ${option.name ?? ''}` : '';
  loading = false;
  form: FormGroup;

  constructor(
    private fb: FormBuilder,
    private assetService: AssetsService,
    private notificationService: NotificationService,
  ) {
    this.form = this.fb.group({
      symbol: ['', [Validators.required, Validators.maxLength(32)]],
      name: ['', [Validators.required, Validators.maxLength(255)]],
      type: [ModelsAssetType.AssetOther, Validators.required],
      isin: ['', [isinValidator()]],
      quote: [null as AssetOption | string | null],
      coefficient: [''],
    }, {validators: followedQuoteValidator});
  }

  /** Prefills the symbol (e.g. with the text typed in the autocomplete). */
  @Input() set initialSymbol(value: string | null | undefined) {
    if (value) {
      this.form.patchValue({symbol: value.toUpperCase()});
    }
  }

  hasError(field: string, error: string): boolean {
    const ctrl = this.form.get(field);
    return !!ctrl && ctrl.invalid && (ctrl.touched || ctrl.dirty) && !!ctrl.errors?.[error];
  }

  /** Quote followed by the asset, once picked. */
  protected get quote(): AssetOption | null {
    const value = this.form.value.quote;
    return value && typeof value === 'object' ? value : null;
  }

  searchQuotes(event: AutoCompleteCompleteEvent) {
    const query = event.query.trim();
    if (query.length < ASSET_SEARCH_MIN_LENGTH) {
      this.quoteGroups = [];
      return;
    }
    this.assetService.searchAssets(query).subscribe({
      next: result => this.quoteGroups = buildQuoteOptionGroups(result),
      error: () => this.quoteGroups = [],
    });
  }

  close() {
    this.visible = false;
    this.visibleChange.emit(false);
  }

  submit() {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return;
    }
    const value = this.form.value;
    const input: ModelsAssetInput = {
      symbol: value.symbol.trim().toUpperCase(),
      name: value.name.trim(),
      type: value.type,
      isin: value.isin ? value.isin.trim().toUpperCase() : undefined,
      ...(this.quote ? {
        ...quoteToPriceMapping(this.quote),
        price_coefficient: normalizePriceCoefficient(value.coefficient) ?? undefined,
      } : {}),
    };

    this.loading = true;
    this.assetService.createAsset(input).pipe(finalize(() => {
      this.loading = false;
    })).subscribe({
      next: (asset: ModelsAsset) => {
        this.notificationService.showToastSuccess('assets.messages.create-success', {symbol: asset.symbol});
        this.created.emit(asset);
        this.form.reset({symbol: '', name: '', type: ModelsAssetType.AssetOther, isin: '', quote: null, coefficient: ''});
        this.close();
      },
      error: (error: ResponseError & {error?: HandlersAssetConflictResponse}) => {
        // Duplicate: reuse the existing asset when the API sends it back
        if (error.status === 409) {
          // (not when following a quote: the existing asset has another price source)
          if (error.error?.asset?.id && !input.price_source_id) {
            this.created.emit(error.error.asset);
            this.close();
            return;
          }
          this.form.get('symbol')?.setErrors({exists: true});
          return;
        }
        handleErrors(error, this.notificationService, () => {
          this.notificationService.showToastError('assets.form.error.invalid', undefined, 'http.400.summary');
        });
      }
    });
  }
}

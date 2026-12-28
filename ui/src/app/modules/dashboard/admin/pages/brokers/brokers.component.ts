import {Component, inject, OnInit, ViewChild} from '@angular/core';
import {
  DashboardContentLayoutComponent
} from "@modules/dashboard/layouts/dashboard-content-layout/dashboard-content-layout.component";
import {Button} from "primeng/button";
import {InputText} from "primeng/inputtext";
import {TranslatePipe, TranslateService} from "@ngx-translate/core";
import {applyFilterGlobal} from "@shared/utils/table";
import {Table, TableModule} from "primeng/table";
import {NotificationService} from "@shared/services/notification.service";
import {PrimeTemplate} from "primeng/api";
import {ModelsBroker, BrokerService} from "@core/api";
import {finalize, Observable, of, switchMap} from "rxjs";
import {FormBuilder, FormsModule, ReactiveFormsModule, Validators} from "@angular/forms";
import {Tag} from "primeng/tag";
import {FileSelectEvent, FileUploadModule} from "primeng/fileupload";
import {DialogMode, DialogService} from "@shared/services/dialog.service";
import {Dialog} from "primeng/dialog";
import { NgTemplateOutlet } from "@angular/common";
import {ToggleSwitch} from "primeng/toggleswitch";
import {ButtonProps} from "primeng/types/button";
import {ConfirmService} from "@shared/services/confirm.service";
import {FormService} from "@shared/services/form.service";
import {BrokerImageService, BrokerWithImage} from "@shared/services/broker-image.service";
import {handleErrors, ResponseError} from "@shared/utils/errors";
import {COUNTRY_PATTERN, countryName} from "@shared/utils/country";
import {Skeleton} from "primeng/skeleton";
import {PermissionDirective} from "@shared/directives/permission.directive";
import {EntityAvatarComponent} from "@shared/components/entity-avatar/entity-avatar.component";
import {RowMenuComponent} from "@shared/components/row-menu/row-menu.component";
import {AuthService} from "@core/services/auth.service";
import {MenuItem} from "primeng/api";

@Component({
    selector: 'app-admin-brokers',
  imports: [
    DashboardContentLayoutComponent,
    Button,
    InputText,
    TranslatePipe,
    PrimeTemplate,
    ReactiveFormsModule,
    TableModule,
    FormsModule,
    Tag,
    FileUploadModule,
    Dialog,
    ToggleSwitch,
    Skeleton,
    PermissionDirective,
    NgTemplateOutlet,
    EntityAvatarComponent,
    RowMenuComponent,
],
    templateUrl: './brokers.component.html',
    styleUrl: './brokers.component.scss'
})
export class BrokersComponent implements OnInit {

  // Global
  loading = true;

  // Table
  brokers!: BrokerWithImage[];
  @ViewChild('dt') dt: Table | undefined;
  protected readonly tablePropertiesFilter = ['name', 'disabled', 'legal_name', 'address', 'country', 'website']
  private readonly authService = inject(AuthService);
  /** Row menus, cached by broker id so the popup keeps its model. */
  private readonly menus = new Map<string, MenuItem[]>();

  // Dialog
  dialogVisible = false;
  broker!: BrokerWithImage;

  // Image: picked in the dialog, uploaded on submit with the name and status
  fileUploadProps: ButtonProps = {
    severity: 'secondary',
    outlined: true,
    size: 'small',
  }
  pendingImage: File | null = null;
  imagePreview: string | null = null;

  constructor(
    private translateService: TranslateService,
    private notificationService: NotificationService,
    private confirmService: ConfirmService,
    private brokerService: BrokerService,
    private brokerImageService: BrokerImageService,
    private fb: FormBuilder,
    protected dialogService: DialogService,
    protected formService: FormService,
  ) {

    this.formService.init(this.fb.group({
      name: ['', Validators.required],
      disabled: [false, Validators.required],
      country: ['', Validators.pattern(COUNTRY_PATTERN)],
      legal_name: ['', Validators.maxLength(200)],
      address: ['', Validators.maxLength(300)],
      website: ['', Validators.maxLength(200)],
    }))

    this.dialogService.init([
      {
        status: DialogMode.CREATE,
        titleLabel: 'admin.brokers.dialog.create-title',
        submitLabel: 'actions.create',
        action: this.createBroker.bind(this),
      },
      {
        status: DialogMode.UPDATE,
        titleLabel: 'admin.brokers.dialog.title',
        submitLabel: 'actions.save',
        action: this.updateBroker.bind(this),
      },
    ]);

    this.dialogService.dialogVisibilityChange.subscribe((isVisible: boolean) => {
      this.dialogVisible = isVisible;
    });
  }

  ngOnInit() {
    this.loadBrokers()
  }

  // Load

  loadBrokers() {
    this.loading = true;
    this.brokerImageService.getBrokersWithImages().pipe(finalize(() => {
      this.loading = false;
    })).subscribe({
      next: (brokers: ModelsBroker[]) => {
        this.brokers = brokers;
        this.menus.clear();
      },
      error: (error: Error) => {
        handleErrors(error, this.notificationService);
      }
    })
  }

  // Utils

  protected countryLabel(code: string): string {
    return countryName(code, this.translateService.getCurrentLang() || 'en');
  }

  getStatusValue(disabled: boolean): string {
    return disabled ? this.translateService.instant('admin.brokers.disabled.true') : this.translateService.instant('admin.brokers.disabled.false');
  }

  getStatusSeverity(disabled: boolean) {
    return disabled ? 'danger' : 'success';
  }

  // Table

  onRowSelect() {
    this.openDialog(DialogMode.UPDATE, this.broker);
  }

  onRowDelete(event: Event, broker:  ModelsBroker) {
    this.confirmService.showDeleteConfirmation({
      event: event,
      message: 'brokers.messages.delete-confirmation',
      accept: () => this.deleteBroker(broker),
    })
  }

  // Dialog

  openDialog(dialogMode: DialogMode, broker?: ModelsBroker) {
    this.clearImage();
    this.dialogService.open(dialogMode);

    switch (dialogMode) {
      case DialogMode.CREATE:
        this.broker = {};
        this.formService.rollbackToDefault()
        break;
      case DialogMode.UPDATE:
        this.broker = {...broker};
        this.formService.patchValue(this.broker);
        break;
    }
  }

  closeDialog() {
    this.clearImage();
    this.broker = {};
    this.formService.reset();
    this.dialogService.close();
  }

  // Brokers

  deleteBroker(broker: ModelsBroker) {
    this.loading = true;
    this.brokerService.deleteBroker(broker.id ?? '').pipe(finalize(() => {
      this.loading = false;
    })).subscribe({
      next: () => {
        this.loadBrokers();
        this.notificationService.showToastSuccess('brokers.messages.delete-success', {name: broker.name})
      },
      error: (error: Error) => {
        handleErrors(error, this.notificationService);
      },
    })
  }

  createBroker() {
    if (this.formService.isInvalid()) {
      return;
    }
    this.loading = true;
    this.brokerService.createBroker(this.formService.getFormValue()).pipe(
      switchMap((broker: ModelsBroker) => this.savePendingImage(broker)),
      finalize(() => this.loading = false),
    ).subscribe({
      next: (broker: ModelsBroker) => this.onSaved('admin.brokers.messages.create-success', broker),
      error: (error: Error) => {
        handleErrors(error, this.notificationService, this.handleBrokerErrors400.bind(this));
      }
    })
  }

  updateBroker() {
    if (this.formService.isInvalid()) {
      return;
    }
    this.loading = true;
    this.brokerService.updateBroker(this.broker.id!, this.formService.getFormValue()).pipe(
      switchMap((broker: ModelsBroker) => this.savePendingImage({...broker, image_id: broker.image_id ?? this.broker.image_id})),
      finalize(() => this.loading = false),
    ).subscribe({
      next: (broker: ModelsBroker) => this.onSaved('admin.brokers.messages.update-success', broker),
      error: (error: Error) => {
        handleErrors(error, this.notificationService, this.handleBrokerErrors400.bind(this));
      }
    })
  }

  private onSaved(message: string, broker: ModelsBroker) {
    this.loadBrokers();
    this.notificationService.showToastSuccess(message, {name: broker.name});
    this.closeDialog();
  }

  // Broker - Errors

  handleBrokerErrors400(error: ResponseError) {
    switch (error.error?.message ?? error.message) {
      case 'name-required':
        this.formService.setFieldErrors('name', ['submit-required']);
        break;
      case 'name-used':
        this.formService.setFieldErrors('name', ['submit-used']);
        break;
      case 'country-invalid':
        this.formService.setFieldErrors('country', ['pattern']);
        break;
      default:
        this.notificationService.showToastError('http.400.detail', undefined, 'http.400.summary')
        break;
    }
  }

  // Broker Images

  onImageSelect(event: FileSelectEvent) {
    const file = event.files?.[0];
    if (!file) return;
    this.clearImage();
    this.pendingImage = file;
    this.imagePreview = URL.createObjectURL(file);
    // A new image alone is a change worth saving
    this.formService.getForm().markAsDirty();
  }

  clearImage() {
    if (this.imagePreview) URL.revokeObjectURL(this.imagePreview);
    this.pendingImage = null;
    this.imagePreview = null;
  }

  /** Uploads the picked image of a saved broker: a first image is created, an existing one replaced. */
  private savePendingImage(broker: ModelsBroker): Observable<ModelsBroker> {
    const file = this.pendingImage;
    if (!file || !broker.id) return of(broker);
    const upload$: Observable<unknown> = broker.image_id
      ? this.brokerService.updateBrokerImage(broker.id, broker.image_id, file)
      : this.brokerService.createBrokerImage(broker.id, file);
    return upload$.pipe(switchMap(() => of(broker)));
  }

  protected readonly applyFilterGlobal = applyFilterGlobal;
  protected readonly DialogMode = DialogMode;

  /** Overflow menu of a row, limited to the actions the user is allowed to perform. */
  rowMenu(broker: BrokerWithImage): MenuItem[] {
    const key = broker.id ?? '';
    let items = this.menus.get(key);
    if (!items) {
      const t = (k: string) => this.translateService.instant(k);
      const can = (p: string) => this.authService.currentUserHasPermission(p);
      items = [
        ...(can('admin.brokers.update') ? [{label: t('actions.edit'), icon: 'pi pi-pencil', command: () => this.openDialog(DialogMode.UPDATE, broker)}] : []),
        ...(can('admin.brokers.delete') ? [{label: t('actions.delete'), icon: 'pi pi-trash', styleClass: 'text-red-500',
          command: (e: {originalEvent?: Event}) => this.onRowDelete(e.originalEvent as Event, broker)}] : []),
      ];
      this.menus.set(key, items);
    }
    return items;
  }
}

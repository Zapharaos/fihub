import {Component, EventEmitter, Input, OnChanges, Output, signal} from '@angular/core';
import {FormBuilder, FormGroup, ReactiveFormsModule, Validators} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {finalize, map, of, switchMap} from 'rxjs';
import {Button} from 'primeng/button';
import {Dialog} from 'primeng/dialog';
import {InputText} from 'primeng/inputtext';
import {Message} from 'primeng/message';
import {BrokerService, ModelsBroker, ModelsBrokerDetails, ModelsBrokerUser} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {COUNTRY_PATTERN} from '@shared/utils/country';
import {handleErrors} from '@shared/utils/errors';

/** The details of a broker for the current user only: an empty field uses the one of the administrator (placeholder). */
@Component({
  selector: 'app-broker-details-dialog',
  imports: [ReactiveFormsModule, TranslatePipe, Dialog, InputText, Message, Button],
  templateUrl: './broker-details-dialog.component.html',
})
export class BrokerDetailsDialogComponent implements OnChanges {
  @Input() visible = false;
  @Input() brokerId = '';
  @Output() visibleChange = new EventEmitter<boolean>();

  protected readonly fields: {name: keyof ModelsBrokerDetails; label: string; max: number}[] = [
    {name: 'legal_name', label: 'admin.brokers.dialog.legal-name', max: 200},
    {name: 'address', label: 'admin.brokers.dialog.address', max: 300},
    {name: 'country', label: 'admin.brokers.dialog.country', max: 2},
    {name: 'website', label: 'admin.brokers.dialog.website', max: 200},
  ];
  protected readonly broker = signal<ModelsBroker | undefined>(undefined);
  protected readonly loading = signal(false);
  protected readonly form: FormGroup;

  constructor(fb: FormBuilder, private brokerService: BrokerService, private notificationService: NotificationService) {
    this.form = fb.group({legal_name: [''], address: [''], country: ['', Validators.pattern(COUNTRY_PATTERN)], website: ['']});
  }

  ngOnChanges(): void {
    if (!this.visible || !this.brokerId) {
      return;
    }
    this.broker.set(undefined);
    this.form.reset();
    this.form.disable();
    this.loading.set(true);
    this.brokerService.listUserBrokers().pipe(
      map(list => list.find(b => b.broker?.id === this.brokerId)),
      // an account can exist without its broker in the list of the user
      switchMap(found => found ? of(found) : this.brokerService.getBroker(this.brokerId).pipe(map((broker): ModelsBrokerUser => ({broker})))),
      finalize(() => this.loading.set(false)),
    ).subscribe({
      next: ({broker, details}) => {
        this.broker.set(broker);
        this.form.reset({legal_name: '', address: '', country: '', website: '', ...details});
        this.form.enable();
      },
      error: error => {
        handleErrors(error, this.notificationService);
        this.close();
      },
    });
  }

  submit(): void {
    if (!this.form.valid || this.loading()) {
      return;
    }
    this.loading.set(true);
    this.brokerService.updateUserBroker(this.brokerId, this.form.getRawValue()).pipe(finalize(() => this.loading.set(false))).subscribe({
      next: () => {
        this.notificationService.showToastSuccess('brokers.messages.edit-success', {name: this.broker()?.name});
        this.close();
      },
      error: error => handleErrors(error, this.notificationService),
    });
  }

  close(): void {
    this.visible = false;
    this.visibleChange.emit(false);
  }
}

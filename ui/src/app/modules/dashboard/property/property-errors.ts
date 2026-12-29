import {NotificationService} from '@shared/services/notification.service';
import {handleErrors, ResponseError} from '@shared/utils/errors';

/** Refusals explained by a message of their own (property.errors.*). */
const REFUSALS = [
  'property-name-invalid', 'property-currency-invalid', 'property-amount-invalid', 'property-share-invalid', 'property-date-invalid',
  'property-valuation-invalid', 'property-limit-exceeded', 'loan-rate-invalid', 'loan-months-invalid', 'loan-payment-invalid',
  'loan-change-invalid',
];

export function showPropertyError(error: ResponseError, notifications: NotificationService): void {
  const code = error.error?.message ?? '';
  if (REFUSALS.includes(code)) {
    notifications.showToastError(`property.errors.${code}`);
  } else {
    handleErrors(error, notifications);
  }
}

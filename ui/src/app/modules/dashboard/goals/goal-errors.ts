import {NotificationService} from '@shared/services/notification.service';
import {handleErrors, ResponseError} from '@shared/utils/errors';

/** Refusals explained by a message of their own (goals.errors.*). */
const REFUSALS = [
  'goal-name-invalid', 'goal-currency-invalid', 'goal-amount-invalid', 'goal-date-invalid', 'goal-share-invalid', 'goal-accounts-invalid',
  'goal-limit-exceeded',
];

export function showGoalError(error: ResponseError, notifications: NotificationService): void {
  const code = error.error?.message ?? '';
  if (REFUSALS.includes(code)) {
    notifications.showToastError(`goals.errors.${code}`);
  } else {
    handleErrors(error, notifications);
  }
}

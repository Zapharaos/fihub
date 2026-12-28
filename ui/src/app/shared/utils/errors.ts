import {NotificationService} from "@shared/services/notification.service";

export interface ResponseError extends Error {
  status?: number;
  error?: {
    message?: string;
    title?: string;
  };
}

/** Refusals (400) explained the same way on every page. */
const REFUSALS: Record<string, string> = {
  'permission-not-grantable': 'admin.roles.form.error.permission-not-grantable',
  'user-more-powerful': 'admin.users.messages.more-powerful',
  'account-blocked': 'auth.sso.errors.account-blocked',
};

export function handleErrors(error: ResponseError, notificationService: NotificationService, handler400?: (error: ResponseError) => void) {
  switch (error.status) {
    case 400:
      if (REFUSALS[error.error?.message ?? '']) {
        notificationService.showToastError(REFUSALS[error.error!.message!]);
        break;
      }
      if (handler400) {
        handler400(error);
        break;
      }
      notificationService.showToastError('http.400.detail', undefined, 'http.400.summary')
      break;
    case 401:
      notificationService.showToastError('http.401.detail', undefined, 'http.401.summary')
      break;
    case 404:
      notificationService.showToastError('http.404.detail', undefined, 'http.404.summary')
      break;
    case 429:
      notificationService.showToastError('http.429.detail', undefined, 'http.429.summary')
      break;
    default:
      notificationService.showToastError('http.500.detail', undefined, 'http.500.summary')
      break;
  }
}

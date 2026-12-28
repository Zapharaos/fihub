import {InjectionToken} from '@angular/core';

/** Name of the HttpOnly session cookie set by the backend (backend/cmd/api/app/authcookie). */
const SESSION_COOKIE = 'fihub_token';

/**
 * Whether the request being rendered carries a session cookie (provided by server.ts). It may be expired: only the
 * browser checks it with the API. Always false in the browser, which cannot read this cookie.
 */
export const HAS_SESSION_COOKIE = new InjectionToken<boolean>('HAS_SESSION_COOKIE', {
  // server.ts gives its providers to the platform: one of the root injector would hide it
  providedIn: 'platform',
  factory: () => false,
});

export function hasSessionCookie(cookieHeader: string | undefined): boolean {
  return (cookieHeader ?? '').split(';').some(cookie => cookie.trim().startsWith(`${SESSION_COOKIE}=`));
}

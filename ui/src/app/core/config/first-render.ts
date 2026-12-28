import {inject, InjectionToken, makeStateKey, TransferState} from '@angular/core';
import type {ModelsAuthConfig} from '@core/api';
import languages from '../../../assets/config/languages.json';

/*
 * What the server must know to draw a page as the browser will: without it, the page changes under the eyes of the
 * visitor when the app starts. Both values are given to the platform by server.ts (see HAS_SESSION_COOKIE).
 */

/** Language chosen in the app, repeated in a cookie for the server (the browser reads its local storage). */
export const LANGUAGE_COOKIE = 'language';

/** Language of the request being rendered. Undefined in the browser. */
export const REQUEST_LANGUAGE = new InjectionToken<string | undefined>('REQUEST_LANGUAGE', {
  providedIn: 'platform',
  factory: () => undefined,
});

/** Public settings of the API (sign-up open, single sign-on), when the server could read them. */
export const REQUEST_AUTH_CONFIG = new InjectionToken<ModelsAuthConfig | null>('REQUEST_AUTH_CONFIG', {
  providedIn: 'platform',
  factory: () => null,
});

/** Same rule as the LanguageService: the language chosen, else the first one of the browser, else English. */
export function requestLanguage(cookieHeader: string | undefined, acceptLanguage: string | undefined): string {
  const chosen = (cookieHeader ?? '').split(';').map(c => c.trim().split('=')).find(([name]) => name === LANGUAGE_COOKIE)?.[1];
  const code = chosen || (acceptLanguage ?? '').trim().split(/[-_,;]/)[0].toLowerCase();
  return languages.some(l => l.code === code) ? code : 'en';
}

const AUTH_CONFIG_KEY = makeStateKey<ModelsAuthConfig | null>('auth-config');

/** The settings the page was drawn with by the server, to start from the same ones in the browser. Null if unknown. */
export function initialAuthConfig(): ModelsAuthConfig | null {
  const state = inject(TransferState);
  const fromServer = inject(REQUEST_AUTH_CONFIG);
  if (fromServer) {
    state.set(AUTH_CONFIG_KEY, fromServer);
  }
  return state.get(AUTH_CONFIG_KEY, null);
}

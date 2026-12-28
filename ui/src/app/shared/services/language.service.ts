import { inject, Injectable, PLATFORM_ID } from '@angular/core';
import {DOCUMENT, isPlatformBrowser} from '@angular/common';

import {TranslateService} from "@ngx-translate/core";
import languages from '../../../assets/config/languages.json';
import {LANGUAGE_COOKIE, REQUEST_LANGUAGE} from "@core/config/first-render";
import {LocalStorageKeys} from "@shared/models/local-storage";

interface Language {
  name: string,
  code: string
}

@Injectable({
  providedIn: 'root'
})
export class LanguageService {
  private readonly localStorageKey = LocalStorageKeys.Language;
  private readonly isBrowser = isPlatformBrowser(inject(PLATFORM_ID));
  private readonly document = inject(DOCUMENT);
  private readonly requestLanguage = inject(REQUEST_LANGUAGE);
  private defaultLanguage = 'en';
  languages: Language[] = [];
  language: Language | undefined;

  constructor(
    private translateService: TranslateService,
  ) {
    // Load the languages from the JSON file
    this.languages = languages;

    // Retrieve the language codes
    const languageCodes = this.languages.map(l => l.code);

    // Setup translate service
    this.translateService.addLangs(languageCodes);
    this.translateService.setFallbackLang(this.defaultLanguage);
  }

  init() {
    // Trying to retrieve the language from local storage
    const code = this.getLanguage();
    if (this.isBrowser && code) {
      this.saveCookie(code); // chosen before the cookie existed, or cookie expired
    }

    // Saved language, else browser language, else the default (also when the saved or browser one is not supported)
    this.language = this.findLanguage(code ?? this.translateService.getBrowserLang() ?? this.defaultLanguage)
      ?? this.findLanguage(this.defaultLanguage);

    // Apply language without saving
    this.applyLanguage();
  }

  setLanguage(language: Language): void {
    // Check if the language is supported
    if (!this.findLanguage(language.code)) {
      console.error('Language not supported', language.code);
      return;
    }

    // Save the language
    this.language = language;
    if (this.isBrowser) {
      localStorage.setItem(this.localStorageKey, language.code);
      this.saveCookie(language.code);
    }
    this.applyLanguage();
  }

  private findLanguage(languageCode: string): Language | undefined {
    return this.languages.find(language => language.code === languageCode);
  }

  private getLanguage(): string | undefined {
    return this.isBrowser ? (localStorage.getItem(this.localStorageKey) || undefined) : this.requestLanguage;
  }

  /** For the server, which renders the first page in this language. */
  private saveCookie(code: string): void {
    this.document.cookie = `${LANGUAGE_COOKIE}=${encodeURIComponent(code)}; path=/; max-age=31536000; samesite=lax`;
  }

  private applyLanguage() {
    this.translateService.use(this.language!.code);
    this.document.documentElement.lang = this.language!.code;
    // Move the selected language to the top of the list
    this.languages = [this.language!, ...languages.filter(lang => lang.code !== this.language!.code)];
  }
}

import {inject, Injectable, TransferState} from '@angular/core';
import {TranslateLoader, TranslationObject} from '@ngx-translate/core';
import {Observable, of} from 'rxjs';
import {REQUEST_LANGUAGE} from '@core/config/first-render';
import en from '../../../assets/i18n/en.json';
import fr from '../../../assets/i18n/fr.json';
import {translationsKey} from './translate-loader';

const TRANSLATIONS: Record<string, TranslationObject> = {en, fr};

/** Server side: translations bundled with the server, the ones of the page being sent to the browser with it. */
@Injectable()
export class ServerTranslateLoader implements TranslateLoader {
  private readonly state = inject(TransferState);
  private readonly language = inject(REQUEST_LANGUAGE);

  getTranslation(lang: string): Observable<TranslationObject> {
    const translations = TRANSLATIONS[lang] ?? {};
    if (lang === this.language) {
      this.state.set(translationsKey(lang), translations);
    }
    return of(translations);
  }
}

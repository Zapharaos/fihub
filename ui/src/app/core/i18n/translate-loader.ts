import {inject, Injectable, makeStateKey, TransferState} from '@angular/core';
import {TranslateLoader, TranslationObject} from '@ngx-translate/core';
import {TranslateHttpLoader} from '@ngx-translate/http-loader';
import {Observable, of} from 'rxjs';

export const translationsKey = (lang: string) => makeStateKey<TranslationObject>(`i18n-${lang}`);

/** Translations sent within the page by the server (no text in the wrong language while they load), else the file. */
@Injectable()
export class PageTranslateLoader implements TranslateLoader {
  private readonly state = inject(TransferState);
  private readonly http = inject(TranslateHttpLoader);

  getTranslation(lang: string): Observable<TranslationObject> {
    const sent = this.state.get(translationsKey(lang), null);
    return sent ? of(sent) : this.http.getTranslation(lang);
  }
}

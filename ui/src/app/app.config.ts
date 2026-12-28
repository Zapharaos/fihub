import {ApplicationConfig, importProvidersFrom, inject, PLATFORM_ID, provideAppInitializer} from '@angular/core';
import { provideRouter } from '@angular/router';
import { provideClientHydration } from '@angular/platform-browser';
import {provideAnimationsAsync} from "@angular/platform-browser/animations/async";
import {provideHttpClient, withInterceptors, withFetch} from "@angular/common/http";
import {provideTranslateLoader, provideTranslateService} from "@ngx-translate/core";
import {PageTranslateLoader} from "@core/i18n/translate-loader";
import {provideTranslateHttpLoader, TranslateHttpLoader} from '@ngx-translate/http-loader';
import { routes } from './app.routes';
import {ConfirmationService, MessageService} from "primeng/api";
import {ApiModule, BASE_PATH} from "@core/api";
import {isPlatformBrowser} from "@angular/common";
import {apiUrl} from "@core/config/api-url";
import {AuthService} from "@core/services/auth.service";
import {authInterceptor} from "@core/interceptors/auth.interceptor";
import {providePrimeNG} from "primeng/config";
import {AppPreset} from "@core/theme/app-preset";
import {NotificationService} from "@shared/services/notification.service";
import {DialogService} from "@shared/services/dialog.service";
import {ConfirmService} from "@shared/services/confirm.service";
import {FormService} from "@shared/services/form.service";
import {patchDatePickerInput} from "@core/primeng/datepicker-input.patch";
import {patchAutoFocus} from "@core/primeng/autofocus.patch";
import {patchDrawerMask} from "@core/primeng/drawer-mask.patch";

// Reliable manual date input in every date picker (see the patch)
patchDatePickerInput();
// No button or password field focused when a page opens (see the patch)
patchAutoFocus();
// The page usable after following a link of the phone menu (see the patch)
patchDrawerMask();

export const appConfig: ApplicationConfig = {
  providers: [
    provideRouter(routes),
    provideClientHydration(),
    provideAnimationsAsync(),
    providePrimeNG({
      ripple: true,
      theme: {
        preset: AppPreset,
        options: {
          darkModeSelector: ".dark",
          cssLayer: {
            name: 'primeng',
            order: 'tailwind-base, primeng, tailwind-utilities'
          }
        }
      }
    }),
    provideHttpClient(withFetch(), withInterceptors([authInterceptor])),
    provideTranslateHttpLoader({prefix: './assets/i18n/', suffix: '.json'}),
    TranslateHttpLoader,
    provideTranslateService({loader: provideTranslateLoader(PageTranslateLoader)}),
    importProvidersFrom(ApiModule),
    {provide: BASE_PATH, useFactory: apiUrl},
    // Browser only: check the cookie session in the background (guards share the same request)
    provideAppInitializer(() => {
      if (isPlatformBrowser(inject(PLATFORM_ID))) {
        inject(AuthService).loadSession().subscribe();
      }
    }),
    MessageService,
    ConfirmationService,
    NotificationService,
    DialogService,
    ConfirmService,
    FormService
  ]
};

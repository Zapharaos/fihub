import { provideServerRendering } from '@angular/ssr';
import { mergeApplicationConfig, ApplicationConfig } from '@angular/core';
import { provideTranslateLoader } from '@ngx-translate/core';
import { ServerTranslateLoader } from '@core/i18n/translate-loader.server';
import { appConfig } from './app.config';

const serverConfig: ApplicationConfig = {
  providers: [
    provideServerRendering(),
    provideTranslateLoader(ServerTranslateLoader),
  ]
};

export const config = mergeApplicationConfig(appConfig, serverConfig);

import { provideZoneChangeDetection } from "@angular/core";
import { bootstrapApplication, BootstrapContext } from '@angular/platform-browser';
import { Theme } from '@primeuix/themes';
import { Base } from 'primeng/base';
import { AppComponent } from './app/app.component';
import { config } from './app/app.config.server';

const bootstrap = (context: BootstrapContext) => {
  // PrimeNG remembers, for the whole process, the styles already written: only the first page rendered would have them
  Base.clearLoadedStyleNames();
  Theme.clearLoadedStyleNames();
  return bootstrapApplication(AppComponent, {...config, providers: [provideZoneChangeDetection(), ...config.providers]}, context);
};

export default bootstrap;

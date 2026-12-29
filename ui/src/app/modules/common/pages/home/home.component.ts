import {PublicHeaderComponent} from '@shared/components/public-header/public-header.component';
import {Component, computed, inject, OnInit, PLATFORM_ID, signal} from '@angular/core';
import {toSignal} from '@angular/core/rxjs-interop';
import {isPlatformBrowser} from '@angular/common';
import { RouterLink } from '@angular/router';
import { TranslatePipe, TranslateService } from '@ngx-translate/core';
import { Button, ButtonDirective, ButtonIcon, ButtonLabel } from 'primeng/button';
import {AuthService} from '@core/api';
import {initialAuthConfig} from '@core/config/first-render';

@Component({
  selector: 'app-home',
  imports: [PublicHeaderComponent, RouterLink, TranslatePipe, Button, ButtonDirective, ButtonIcon, ButtonLabel],
  templateUrl: './home.component.html',
  styleUrl: './home.component.scss'
})
export class HomeComponent implements OnInit {
  protected readonly repoUrl = 'https://github.com/Zapharaos/fihub';
  protected readonly features = [
    {key: 'portfolio', icon: 'pi-chart-line'},
    {key: 'cash-flow', icon: 'pi-calculator'},
    {key: 'net-worth', icon: 'pi-warehouse'},
    {key: 'goals', icon: 'pi-flag'},
    {key: 'tax', icon: 'pi-file'},
    {key: 'simulation', icon: 'pi-sliders-h'},
    {key: 'sync', icon: 'pi-sync'},
    {key: 'imports', icon: 'pi-upload'},
    {key: 'security', icon: 'pi-shield'},
  ];
  protected readonly privacyPoints = ['own-server', 'no-tracking', 'open-code', 'export'];
  protected readonly installCommands = [
    'git clone https://github.com/Zapharaos/fihub.git && cd fihub/deploy',
    'cp .env.example .env   # fill in the public URL and the secrets',
    './deploy.sh <version>  # a release tag, see the GitHub releases',
  ].join('\n');
  protected readonly copied = signal(false);

  /** Known by the server in most cases, else hidden until the API confirms that signups are open */
  protected readonly signupEnabled = signal(!!initialAuthConfig()?.signup_enabled);

  private readonly translate = inject(TranslateService);
  private readonly langChange = toSignal(this.translate.onLangChange);
  /** The English screenshots have no suffix */
  private readonly shotSuffix = computed(() => {
    this.langChange();
    return this.translate.getCurrentLang() === 'fr' ? '-fr' : '';
  });

  private readonly platformId = inject(PLATFORM_ID);
  private readonly authService = inject(AuthService);

  ngOnInit(): void {
    // Checked again in the browser: the server keeps this setting for a few seconds
    if (isPlatformBrowser(this.platformId)) {
      this.authService.authConfig().subscribe(config => this.signupEnabled.set(!!config.signup_enabled));
    }
  }

  /** Screenshot of a page in the language of the site */
  protected shot(name: string): string {
    return `assets/screenshots/${name}-dark${this.shotSuffix()}.webp`;
  }

  protected copy(): void {
    navigator.clipboard?.writeText(this.installCommands).then(() => {
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 2000);
    });
  }
}

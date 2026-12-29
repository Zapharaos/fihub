import {Component, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {Button} from 'primeng/button';
import {InputText} from 'primeng/inputtext';
import {Message} from 'primeng/message';
import {Textarea} from 'primeng/textarea';
import {ToggleSwitch} from 'primeng/toggleswitch';
import {AdminService, AuthService, ModelsAuthConfig, ModelsOIDCSettings} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {ResponseError} from '@shared/utils/errors';

/** List settings edited as one entry per line */
type ListField = 'additional_scopes' | 'allowed_roles' | 'admin_roles' | 'role_mapping';
type UrlField = 'redirect_url';

/** Single sign-on (OpenID Connect) settings of the instance */
@Component({
  selector: 'app-admin-sso',
  imports: [FormsModule, TranslatePipe, Button, InputText, Textarea, ToggleSwitch, Message],
  templateUrl: './sso.component.html',
})
export class AdminSsoComponent implements OnInit {
  protected readonly loading = signal(true);
  protected readonly saving = signal(false);
  protected settings: ModelsOIDCSettings = {};
  /** Textarea contents of the list settings */
  protected lists: Record<ListField, string> = {additional_scopes: '', allowed_roles: '', admin_roles: '', role_mapping: ''};
  /** One field per URL (one per domain); the API takes them comma separated */
  protected urls: Record<UrlField, string[]> = {redirect_url: ['']};
  /** Signup setting of the instance, followed until single sign-on has its own */
  protected readonly authConfig = signal<ModelsAuthConfig>({});
  /** Write only: empty keeps the stored secret */
  protected clientSecret = '';

  constructor(
    private adminService: AdminService,
    private authService: AuthService,
    private notificationService: NotificationService,
  ) {}

  ngOnInit(): void {
    this.authService.authConfig().subscribe({next: config => this.authConfig.set(config), error: () => undefined});
    this.adminService.getOIDCSettings().subscribe({
      next: settings => this.load(settings),
      error: () => this.loading.set(false),
    });
  }

  /** Whether the first login of an unknown email creates an account */
  protected signupEnabled(): boolean {
    const {signup_enabled, signup_locked} = this.authConfig();
    return !signup_locked && !!(this.settings.signup_enabled ?? signup_enabled);
  }

  protected save(): void {
    const toList = (value: string) => value.split('\n').map(v => v.trim()).filter(Boolean);
    this.saving.set(true);
    this.adminService.setOIDCSettings({
      ...this.settings,
      client_secret: this.clientSecret || undefined,
      additional_scopes: toList(this.lists.additional_scopes),
      allowed_roles: toList(this.lists.allowed_roles),
      admin_roles: toList(this.lists.admin_roles),
      role_mapping: toList(this.lists.role_mapping),
      redirect_url: this.joinUrls('redirect_url'),
    }).subscribe({
      next: settings => {
        this.load(settings);
        this.saving.set(false);
        this.notificationService.showToastSuccess('admin.sso.messages.saved');
      },
      error: (error: ResponseError) => {
        this.saving.set(false);
        const code = error.error?.message;
        this.notificationService.showToastError(code?.startsWith('oidc-') ? `admin.sso.errors.${code}` : 'admin.sso.errors.save');
      },
    });
  }

  private load(settings: ModelsOIDCSettings): void {
    this.settings = settings;
    this.clientSecret = '';
    for (const field of Object.keys(this.lists) as ListField[]) {
      this.lists[field] = (settings[field] ?? []).join('\n');
    }
    for (const field of Object.keys(this.urls) as UrlField[]) {
      const urls = (settings[field] ?? '').split(',').map(v => v.trim()).filter(Boolean);
      this.urls[field] = urls.length ? urls : [''];
    }
    this.loading.set(false);
  }

  protected addUrl(field: UrlField): void {
    this.urls[field].push('');
  }

  protected removeUrl(field: UrlField, index: number): void {
    this.urls[field].splice(index, 1);
    if (!this.urls[field].length) {
      this.urls[field].push('');
    }
  }

  private joinUrls(field: UrlField): string {
    return this.urls[field].map(v => v.trim()).filter(Boolean).join(',');
  }
}

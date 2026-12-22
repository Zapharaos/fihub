import {Component, computed, inject, OnInit, signal} from '@angular/core';
import {FormsModule} from '@angular/forms';
import {TranslatePipe} from '@ngx-translate/core';
import {Button} from 'primeng/button';
import {Dialog} from 'primeng/dialog';
import {ProgressSpinner} from 'primeng/progressspinner';
import {InputText} from 'primeng/inputtext';
import {BASE_PATH, MCPService, ModelsMCPToken, ModelsMCPTokenCreated} from '@core/api';
import {NotificationService} from '@shared/services/notification.service';
import {UtcDatePipe} from '@shared/pipes/utc-date.pipe';
import {handleErrors} from '@shared/utils/errors';

export type McpTokenStatus = 'active' | 'expired' | 'revoked';

export function mcpTokenStatus(t: ModelsMCPToken, now = Date.now()): McpTokenStatus {
  if (t.revoked_at) return 'revoked';
  if (t.expires_at && new Date(t.expires_at).getTime() <= now) return 'expired';
  return 'active';
}

/** Personal access tokens for MCP clients (token value shown once at creation). */
@Component({
  selector: 'app-mcp',
  imports: [TranslatePipe, FormsModule, Button, Dialog, InputText, ProgressSpinner, UtcDatePipe],
  template: `
    <div class="flex flex-col gap-6">
      <section
        class="rounded-xl border border-surface-200 dark:border-surface-800 bg-surface-0 dark:bg-surface-900/40 p-6 sm:p-8">
        <div class="flex flex-col gap-0.5 mb-6">
          <h2 class="text-base font-semibold m-0">{{ 'profile.mcp.connect.title' | translate }}</h2>
          <p class="text-xs text-surface-500 dark:text-surface-400 m-0">
            {{ 'profile.mcp.connect.description' | translate }}
          </p>
        </div>
        @for (client of clients(); track client.key) {
          <div class="mb-4">
            <div class="flex items-center justify-between gap-2 mb-1">
              <h3 class="text-sm font-medium m-0">{{ 'profile.mcp.connect.' + client.key | translate }}</h3>
              <p-button
                size="small"
                severity="secondary"
                [text]="true"
                icon="pi pi-copy"
                [ariaLabel]="'profile.mcp.connect.copy' | translate: {client: ('profile.mcp.connect.' + client.key | translate)}"
                (onClick)="copy(client.config, 'profile.mcp.connect.copied')" />
            </div>
            <pre class="m-0 p-3 rounded-lg bg-surface-100 dark:bg-surface-800 text-xs overflow-x-auto"><code>{{ client.config }}</code></pre>
          </div>
        }
        <p class="text-xs text-surface-500 dark:text-surface-400 m-0">{{ 'profile.mcp.connect.note' | translate }}</p>
      </section>

      <section
        class="rounded-xl border border-surface-200 dark:border-surface-800 bg-surface-0 dark:bg-surface-900/40 p-6 sm:p-8">
        <div class="flex items-start justify-between gap-4 mb-6">
          <div class="flex flex-col gap-0.5">
            <h2 class="text-base font-semibold m-0">{{ 'profile.mcp.tokens.title' | translate }}</h2>
            <p class="text-xs text-surface-500 dark:text-surface-400 m-0">
              {{ 'profile.mcp.tokens.description' | translate }}
            </p>
          </div>
          <p-button
            size="small"
            icon="pi pi-plus"
            [label]="'profile.mcp.tokens.create' | translate"
            (onClick)="openCreate()" />
        </div>

        @if (created(); as c) {
          <div
            class="mb-6 rounded-lg border border-primary-200 dark:border-primary-500/30 bg-primary-50 dark:bg-primary-500/10 p-4">
            <div class="flex items-start gap-2 mb-3">
              <i class="pi pi-check-circle text-primary-500 mt-0.5"></i>
              <div class="flex flex-col gap-0.5">
                <span class="text-sm font-medium">{{ 'profile.mcp.tokens.created-once' | translate }}</span>
              </div>
            </div>
            <div class="flex items-center gap-2">
              <code
                class="flex-1 min-w-0 truncate rounded-md bg-surface-0 dark:bg-surface-900 border border-surface-200 dark:border-surface-700 px-3 py-2 font-mono text-xs">
                {{ c.token }}
              </code>
              <p-button
                size="small"
                severity="secondary"
                icon="pi pi-copy"
                [ariaLabel]="'profile.mcp.tokens.copy' | translate"
                (onClick)="copy(c.token)" />
            </div>
          </div>
        }

        @if (loading()) {
          <div class="flex justify-center py-10">
            <p-progressspinner strokeWidth="4" [style]="{ width: '2.25rem', height: '2.25rem' }" />
          </div>
        } @else {
          <ul class="flex flex-col divide-y divide-surface-200 dark:divide-surface-800 list-none m-0 p-0">
            @for (t of tokens(); track t.id) {
              <li class="flex items-center gap-4 py-4 first:pt-0 last:pb-0">
                <span
                  class="inline-flex items-center justify-center w-9 h-9 rounded-lg bg-surface-100 dark:bg-surface-800 text-surface-500 shrink-0">
                  <i class="pi pi-key text-sm"></i>
                </span>

                <div class="flex flex-col min-w-0 flex-1">
                  <div class="flex items-center gap-2">
                    <span class="text-sm font-medium truncate">{{ t.name }}</span>
                    @switch (status(t)) {
                      @case ('active') {
                        <span
                          class="px-2 py-0.5 rounded-full text-[11px] font-medium bg-primary-100 dark:bg-primary-500/15 text-primary-700 dark:text-primary-400">
                          {{ 'profile.mcp.status.active' | translate }}
                        </span>
                      }
                      @case ('expired') {
                        <span
                          class="px-2 py-0.5 rounded-full text-[11px] font-medium bg-amber-100 dark:bg-amber-500/15 text-amber-700 dark:text-amber-400">
                          {{ 'profile.mcp.status.expired' | translate }}
                        </span>
                      }
                      @case ('revoked') {
                        <span
                          class="px-2 py-0.5 rounded-full text-[11px] font-medium bg-surface-200 dark:bg-surface-700 text-surface-500 dark:text-surface-400">
                          {{ 'profile.mcp.status.revoked' | translate }}
                        </span>
                      }
                    }
                  </div>
                  <span class="text-xs text-surface-500 dark:text-surface-400 truncate">
                    {{ 'profile.mcp.tokens.created' | translate }}: {{ t.created_at | utcDate: dateTime }}
                    @if (t.last_used_at) {
                      · {{ 'profile.mcp.tokens.last-used' | translate }}: {{ t.last_used_at | utcDate: dateTime }}
                    } @else {
                      · {{ 'profile.mcp.tokens.never' | translate }}
                    }
                    @if (t.expires_at) {
                      · {{ 'profile.mcp.tokens.expires' | translate }}: {{ t.expires_at | utcDate: dateTime }}
                    }
                  </span>
                  @if (t.usage?.length) {
                    <details class="mt-1 text-xs text-surface-500 dark:text-surface-400">
                      <summary class="cursor-pointer">{{ 'profile.mcp.usage.summary' | translate: usageTotals(t) }}</summary>
                      <ul class="flex flex-col gap-1 list-none m-0 mt-2 p-0">
                        @for (u of t.usage; track u.tool) {
                          <li>
                            <span class="font-medium text-surface-700 dark:text-surface-200">{{ 'profile.mcp.usage.tools.' + u.tool | translate }}</span>:
                            {{ u.calls }}
                            @if (u.errors) {
                              ({{ 'profile.mcp.usage.errors' | translate: {count: u.errors} }})
                            }
                            · {{ 'profile.mcp.usage.last' | translate }}: {{ u.last_called_at | utcDate: dateTime }}
                          </li>
                        }
                      </ul>
                    </details>
                  }
                </div>

                @if (status(t) === 'active') {
                  <p-button
                    size="small"
                    severity="danger"
                    [text]="true"
                    icon="pi pi-times"
                    [label]="'profile.mcp.tokens.revoke' | translate"
                    (onClick)="revoke(t)" />
                }
              </li>
            } @empty {
              <li class="py-8 text-center text-sm text-surface-500">
                {{ 'profile.mcp.tokens.empty' | translate }}
              </li>
            }
          </ul>
        }
      </section>
    </div>

    <p-dialog
      [(visible)]="dialogVisible"
      [modal]="true"
      [draggable]="false"
      [style]="{ width: '26rem' }"
      [header]="'profile.mcp.tokens.create' | translate">
      <div class="flex flex-col gap-4 pt-2">
        <div class="flex flex-col gap-1.5">
          <label for="tokenName" class="text-xs font-medium uppercase tracking-wide text-surface-500">
            {{ 'profile.mcp.tokens.name' | translate }}
          </label>
          <input pInputText id="tokenName" type="text" maxlength="100" class="w-full" [(ngModel)]="name" />
        </div>
        <div class="flex flex-col gap-1.5">
          <label for="tokenExpiry" class="text-xs font-medium uppercase tracking-wide text-surface-500">
            {{ 'profile.mcp.tokens.expires-days' | translate }}
          </label>
          <input pInputText id="tokenExpiry" type="number" min="0" max="365" class="w-full" [(ngModel)]="expiresDays" />
          <small class="text-surface-500">{{ 'profile.mcp.tokens.expires-hint' | translate }}</small>
        </div>
        <div class="flex justify-end gap-2 pt-2">
          <p-button
            type="button"
            size="small"
            severity="secondary"
            [text]="true"
            [label]="'profile.mcp.tokens.cancel' | translate"
            (onClick)="dialogVisible = false" />
          <p-button
            size="small"
            [label]="'profile.mcp.tokens.create' | translate"
            [loading]="creating()"
            [disabled]="creating() || !name.trim()"
            (onClick)="create()" />
        </div>
      </div>
    </p-dialog>
  `,
})
export class McpComponent implements OnInit {
  private readonly api = inject(MCPService);
  private readonly toast = inject(NotificationService);
  private readonly apiOrigin = inject(BASE_PATH);

  protected readonly dateTime: Intl.DateTimeFormatOptions = {dateStyle: 'medium', timeStyle: 'short'};
  protected readonly tokens = signal<ModelsMCPToken[]>([]);
  protected readonly loading = signal(true);
  protected readonly creating = signal(false);
  protected readonly created = signal<ModelsMCPTokenCreated | null>(null);
  protected dialogVisible = false;
  protected name = '';
  protected expiresDays: number | null = 90;

  /** Configuration of each client, holding the token just created when there is one. */
  protected readonly clients = computed(() => {
    const url = `${this.apiOrigin}/api/v1/mcp`;
    const authorization = `Bearer ${this.created()?.token || 'fihub_mcp_...'}`;
    const json = (server: object) => JSON.stringify({mcpServers: {fihub: server}}, null, 2);
    return [
      {key: 'claude-code', config: `claude mcp add --transport http fihub ${url} --header "Authorization: ${authorization}"`},
      // Claude Desktop only starts local programs from its file. The header goes through a variable: on Windows, the
      // spaces of an argument are lost.
      {key: 'claude-desktop', config: json({
        command: 'npx',
        args: ['-y', 'mcp-remote', url, '--header', 'Authorization:${AUTHORIZATION}'],
        env: {AUTHORIZATION: authorization},
      })},
      {key: 'other', config: json({url, headers: {Authorization: authorization}})},
    ];
  });

  ngOnInit(): void {
    this.load();
  }

  protected status(t: ModelsMCPToken): McpTokenStatus {
    return mcpTokenStatus(t);
  }

  protected usageTotals(t: ModelsMCPToken): {today: number; month: number} {
    const sum = (key: 'today' | 'calls') => (t.usage ?? []).reduce((total, u) => total + (u[key] ?? 0), 0);
    return {today: sum('today'), month: sum('calls')};
  }

  protected load(): void {
    this.api.listMCPTokens().subscribe({
      next: (list) => {
        this.tokens.set(list ?? []);
        this.loading.set(false);
      },
      error: () => this.loading.set(false),
    });
  }

  protected openCreate(): void {
    this.name = '';
    this.expiresDays = 90;
    this.dialogVisible = true;
  }

  protected create(): void {
    this.creating.set(true);
    // An emptied field means no expiration, which the API expects as 0 (omitted = 90 days)
    const days = Number(this.expiresDays) || 0;
    this.api.createMCPToken({name: this.name.trim(), expires_days: days}).subscribe({
      next: (token) => {
        this.creating.set(false);
        this.dialogVisible = false;
        this.created.set(token);
        this.load();
      },
      error: (e: Error) => {
        this.creating.set(false);
        handleErrors(e, this.toast);
      },
    });
  }

  protected revoke(t: ModelsMCPToken): void {
    if (!t.id) return;
    this.api.revokeMCPToken(t.id).subscribe({
      next: () => {
        if (this.created()?.id === t.id) this.created.set(null);
        this.toast.showToastSuccess('profile.mcp.tokens.revoked');
        this.load();
      },
      error: (e: Error) => handleErrors(e, this.toast),
    });
  }

  protected copy(text: string | undefined, message = 'profile.mcp.tokens.copied'): void {
    if (!text || typeof navigator === 'undefined' || !navigator.clipboard) return;
    navigator.clipboard.writeText(text).then(() => this.toast.showToastSuccess(message));
  }
}

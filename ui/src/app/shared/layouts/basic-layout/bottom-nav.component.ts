import { ChangeDetectionStrategy, Component, inject, input, output } from '@angular/core';
import { RouterLink, RouterLinkActive } from '@angular/router';
import { TranslatePipe } from '@ngx-translate/core';

import { CommandPaletteService } from '@core/search';
import { LayoutItem } from '@shared/models/layout-item';
import { InboxService } from '@shared/services/inbox.service';

/**
 * Mobile-only bottom bar, the only navigation there: the primary features, the search, and the menu holding
 * everything else (with a dot for the unread notifications). Hidden at `md`+ where the sidebar takes over.
 */
@Component({
  selector: 'app-bottom-nav',
  imports: [RouterLink, RouterLinkActive, TranslatePipe],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './bottom-nav.component.html',
})
export class BottomNavComponent {
  protected readonly palette = inject(CommandPaletteService);
  protected readonly inbox = inject(InboxService);

  /** Primary tabs (already filtered by permissions). */
  readonly items = input.required<readonly LayoutItem[]>();
  /** The menu button was pressed. */
  readonly menu = output<void>();
}

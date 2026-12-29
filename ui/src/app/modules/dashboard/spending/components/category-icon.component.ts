import {ChangeDetectionStrategy, Component, input} from '@angular/core';
import {isImage} from '../spending-utils';

/** Icon of a category: an emoji or the image of the user. Decorative, the name of the category is next to it. */
@Component({
  selector: 'app-category-icon',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {'class': 'inline-flex shrink-0 items-center justify-center align-middle w-[1.4em]', 'aria-hidden': 'true'},
  template: `@if (isImage(icon())) { <img [src]="icon()" alt="" class="w-[1.4em] h-[1.4em] rounded object-contain" /> } @else { {{ icon() }} }`,
})
export class CategoryIconComponent {
  readonly icon = input.required<string>();
  protected readonly isImage = isImage;
}

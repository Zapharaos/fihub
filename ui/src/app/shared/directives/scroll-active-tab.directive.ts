import {Directive, ElementRef, inject} from '@angular/core';
import {takeUntilDestroyed} from '@angular/core/rxjs-interop';
import {RouterLinkActive} from '@angular/router';

/** Tab of a row that scrolls sideways: brought into view when it becomes the active one. */
@Directive({selector: 'a[appScrollActiveTab]'})
export class ScrollActiveTabDirective {
  constructor() {
    const tab = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    inject(RouterLinkActive).isActiveChange.pipe(takeUntilDestroyed()).subscribe(active => {
      if (active) {
        tab.scrollIntoView?.({block: 'nearest', inline: 'center'}); // absent on the server
      }
    });
  }
}

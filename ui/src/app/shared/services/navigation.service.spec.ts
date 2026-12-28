import {Component} from '@angular/core';
import {ViewportScroller} from '@angular/common';
import {TestBed} from '@angular/core/testing';
import {provideRouter, Router} from '@angular/router';
import {NavigationService} from './navigation.service';

@Component({template: ''})
class PageComponent {}

describe('NavigationService scroll', () => {
  it('opens another page at its top, and leaves filters alone', async () => {
    const scrollToPosition = jest.fn();
    TestBed.configureTestingModule({
      providers: [
        provideRouter([{path: '**', component: PageComponent}]),
        {provide: ViewportScroller, useValue: {scrollToPosition}},
      ],
    });
    TestBed.inject(NavigationService);
    const router = TestBed.inject(Router);

    await router.navigateByUrl('/assets');
    await router.navigateByUrl('/assets?page=2');
    expect(scrollToPosition).not.toHaveBeenCalled();

    await router.navigateByUrl('/transactions');
    expect(scrollToPosition).toHaveBeenCalledTimes(1);
  });
});

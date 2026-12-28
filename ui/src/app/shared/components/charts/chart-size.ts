import {afterNextRender, DestroyRef, ElementRef, inject, signal, Signal} from '@angular/core';
import {ChartGeometry} from '@shared/utils/portfolio-charts';

/** Below this width (px) the drawing is scaled down rather than squeezed. */
const MIN_DRAW_WIDTH = 420;

/**
 * Geometry following the size of the `#plot` box of a chart: the drawing fills the box (its height
 * included, so a chart stretched next to a taller card grows), with the text kept at its size.
 */
export function responsiveGeometry(base: ChartGeometry, box: Signal<ElementRef<HTMLElement> | undefined>): Signal<ChartGeometry> {
  const size = signal<ChartGeometry>(base);
  const destroyRef = inject(DestroyRef);
  afterNextRender(() => {
    const el = box()?.nativeElement;
    if (!el || typeof ResizeObserver === 'undefined') {
      return;
    }
    const fit = (width: number, height: number) => {
      if (width <= 0 || height <= 0) {
        return;
      }
      const w = Math.max(width, MIN_DRAW_WIDTH);
      const h = Math.round(height * (w / width));
      const current = size();
      if (Math.abs(current.width - w) > 1 || Math.abs(current.height - h) > 1) {
        size.set({...base, width: Math.round(w), height: h});
      }
    };
    // Now, before the first paint: the observer alone would first show the chart at its default size
    fit(el.clientWidth, el.clientHeight);
    const observer = new ResizeObserver(([entry]) => fit(entry.contentRect.width, entry.contentRect.height));
    observer.observe(el);
    destroyRef.onDestroy(() => observer.disconnect());
  });
  return size.asReadonly();
}

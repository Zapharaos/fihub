import {AutoFocus} from 'primeng/autofocus';

interface AutoFocusInternals {
  autofocus: boolean | undefined;
  onAfterContentChecked(): void;
}

let applied = false;

/**
 * PrimeNG 21 only reads `false` as "no autofocus", but its buttons and password fields pass `undefined`: all of them
 * got the HTML `autofocus` attribute, so that a page opened focused on, and scrolled to, any of them.
 * Applied once, globally, from app.config.ts.
 */
export function patchAutoFocus(): void {
  if (applied) {
    return;
  }
  applied = true;
  const proto = AutoFocus.prototype as unknown as AutoFocusInternals;
  const original = proto.onAfterContentChecked;
  proto.onAfterContentChecked = function (this: AutoFocusInternals) {
    this.autofocus ??= false;
    original.call(this);
  };
}

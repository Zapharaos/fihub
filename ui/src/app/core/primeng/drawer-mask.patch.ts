import {Drawer} from 'primeng/drawer';

interface DrawerInternals {
  mask: HTMLElement | null | undefined;
  destroyModal(): void;
  onDestroy(): void;
}

let applied = false;

/**
 * PrimeNG 21 leaves the mask of a drawer over the page, which cannot be used anymore, when the drawer is destroyed
 * while closing: a link of the phone menu to a page with another layout (settings, help, profile, notifications).
 * Applied once, globally, from app.config.ts.
 */
export function patchDrawerMask(): void {
  if (applied) {
    return;
  }
  applied = true;
  const proto = Drawer.prototype as unknown as DrawerInternals;
  const original = proto.onDestroy;
  proto.onDestroy = function (this: DrawerInternals) {
    original.call(this);
    if (this.mask) {
      this.destroyModal();
    }
  };
}

// Not in the node environment: its EventTarget is the one of the Jest process, and zone.js, patching it, crashes on the
// internal messages of Node's worker threads
if (typeof window !== 'undefined') {
  jest.requireActual<typeof import('jest-preset-angular/setup-env/zone')>('jest-preset-angular/setup-env/zone')
    .setupZoneTestEnv();
}

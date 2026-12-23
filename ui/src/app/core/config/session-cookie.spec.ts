import {hasSessionCookie} from './session-cookie';

describe('hasSessionCookie', () => {
  it.each([
    ['fihub_token=abc', true],
    ['theme=dark; fihub_token=abc', true],
    ['other_fihub_token=abc', false],
    ['theme=fihub_token', false],
    [undefined, false],
  ])('%s: %s', (header, expected) => expect(hasSessionCookie(header)).toBe(expected));
});

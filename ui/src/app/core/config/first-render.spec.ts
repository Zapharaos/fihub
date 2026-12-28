import {requestLanguage} from './first-render';

describe('requestLanguage', () => {
  it.each([
    [undefined, 'fr-FR,fr;q=0.9,en;q=0.8', 'fr'],
    [undefined, 'en-US,en;q=0.9,fr;q=0.8', 'en'],
    [undefined, 'FR', 'fr'],
    [undefined, 'de-DE,fr;q=0.5', 'en'],
    [undefined, undefined, 'en'],
    ['fihub_token=abc; language=fr', 'en-US', 'fr'],
    ['language=en', 'fr-FR', 'en'],
    ['language=../../etc', 'fr-FR', 'en'],
    ['other_language=fr', 'en-US', 'en'],
  ])('cookie %s, header %s: %s', (cookie, header, expected) => expect(requestLanguage(cookie, header)).toBe(expected));
});

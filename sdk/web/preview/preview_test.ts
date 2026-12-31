import {beforeAll, beforeEach, describe, expect, it} from 'vitest';

import type {PopupContent} from '../src/popup_elements.js';

describe('the script of the preview', () => {
  const nothing: PopupContent = {
    headline: '',
    body: '',
    imageUrl: '',
    buttonLabel: '',
    buttonUrl: '',
    buttonColor: '',
  };

  function receive(content: Partial<PopupContent>, origin = location.origin) {
    window.dispatchEvent(
      new MessageEvent('message', {data: {...nothing, ...content}, origin}),
    );
  }

  /** Returns the Shadow DOM of the shown popups. */
  function shownPopups(): ShadowRoot[] {
    return [...document.querySelectorAll('madeleine-popup')].map(
      host => host.shadowRoot!,
    );
  }

  beforeAll(async () => {
    document.body.dataset.websiteOrigin = 'https://www.example.com';
    await import('./preview.js');
  });

  beforeEach(() => {
    receive(nothing);
  });

  it('shows the popup with the values received last', () => {
    receive({headline: 'Sale'});
    receive({headline: 'Sale now on', imageUrl: 'blob:image'});

    const popups = shownPopups();
    expect(popups).toHaveLength(1);
    expect(popups[0].querySelector('dialog')!.open).toBe(true);
    expect(popups[0].querySelector('h2')!.textContent).toBe('Sale now on');
    expect(popups[0].querySelector('img')!.src).toBe('blob:image');
  });

  it('shows nothing when no value is entered', () => {
    receive({headline: 'Sale'});
    receive(nothing);

    expect(shownPopups()).toHaveLength(0);
  });

  it('ignores messages from other origins', () => {
    receive({headline: 'Sale'}, 'https://other.example.com');

    expect(shownPopups()).toHaveLength(0);
  });

  it.each([
    {
      name: 'a path on the website',
      buttonUrl: '/sale?from=popup',
      want: 'https://www.example.com/sale?from=popup',
    },
    {
      name: 'an https URL',
      buttonUrl: 'https://shop.example.com/',
      want: 'https://shop.example.com/',
    },
    {
      name: 'a path to another host',
      buttonUrl: '//other.example.com/',
      want: null,
    },
    {
      name: 'a path to another host with a backslash',
      buttonUrl: '/\\other.example.com/',
      want: null,
    },
    {
      name: 'a URL that runs a script',
      buttonUrl: 'javascript:alert(1)',
      want: null,
    },
    {name: 'nothing', buttonUrl: '', want: null},
  ])('links the button to $name as the website does', ({buttonUrl, want}) => {
    receive({headline: 'Sale', buttonUrl});

    const action = shownPopups()[0].querySelector('a')!;
    expect(action.getAttribute('href')).toBe(want);
  });
});

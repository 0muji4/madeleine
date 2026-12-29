import {create, fromBinary, toBinary} from '@bufbuild/protobuf';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event.js';
import {
  CollectRequestSchema,
  CollectResponseSchema,
} from './gen/madeleine/v1/collect_pb.js';
import {saveEvents} from './storage.js';

describe('init', () => {
  const fetch = vi.fn<typeof globalThis.fetch>();
  const {pushState, replaceState} = history;

  /** Returns the names and URLs of the events sent in each request. */
  function sentEvents(): string[][] {
    return fetch.mock.calls.map(([, init]) =>
      fromBinary(CollectRequestSchema, init?.body as Uint8Array).events.map(
        event => `${event.name} ${event.url}`,
      ),
    );
  }

  /** Loads the SDK module in the same state as when a page is newly loaded. */
  async function loadSDK() {
    vi.resetModules();
    return import('./index');
  }

  /** Dispatches the same pageshow event as when the browser restores a page from the bfcache. */
  function restoreFromBFCache() {
    dispatchEvent(Object.assign(new Event('pageshow'), {persisted: true}));
  }

  beforeEach(() => {
    vi.useFakeTimers();
    fetch.mockReset();
    fetch.mockImplementation(() =>
      Promise.resolve(new Response(null, {status: 200})),
    );
    vi.stubGlobal('fetch', fetch);
    replaceState.call(history, null, '', '/items?id=123&t=secret');
    vi.spyOn(globalThis, 'addEventListener');
    vi.spyOn(document, 'addEventListener');
  });

  afterEach(() => {
    // Remove the listeners of this test's SDK, so that only the SDK loaded in the next test receives events.
    for (const target of [globalThis, document]) {
      for (const [type, listener] of vi.mocked(target.addEventListener).mock
        .calls) {
        target.removeEventListener(type, listener);
      }
    }
    history.pushState = pushState;
    history.replaceState = replaceState;
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    sessionStorage.clear();
    localStorage.clear();
    document.body.replaceChildren();
  });

  /** Makes the next call to fetch return the year-end sale popup for each page view sent. */
  function respondWithPopupOnce() {
    fetch.mockImplementationOnce((_, init) => {
      const {events} = fromBinary(
        CollectRequestSchema,
        init?.body as Uint8Array,
      );
      const response = create(CollectResponseSchema, {
        decisions: events
          .filter(event => event.name === 'page_view')
          .map(pageView => ({
            eventId: pageView.eventId,
            popup: {
              popupId: '0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21',
              headline: 'Year-end sale now on',
              buttonLabel: 'Shop the sale',
              buttonUrl: '/sale',
            },
            delayMs: 5000,
          })),
      });
      return Promise.resolve(
        new Response(toBinary(CollectResponseSchema, response), {status: 200}),
      );
    });
  }

  it('shows the popup 5 seconds after the page view', async () => {
    respondWithPopupOnce();
    const sdk = await loadSDK();
    sdk.init();

    // The SDK sends the page view at once, and the popup that the delivery server decided arrives then.
    await vi.advanceTimersByTimeAsync(4999);
    expect(document.querySelector('madeleine-popup')).toBeNull();
    await vi.advanceTimersByTimeAsync(1);

    expect(document.querySelector('madeleine-popup')).not.toBeNull();
  });

  it('drops the popup when the page changes by pushState within 5 seconds', async () => {
    respondWithPopupOnce();
    const sdk = await loadSDK();
    sdk.init();
    await vi.advanceTimersByTimeAsync(3000);

    history.pushState(null, '', '/cart');
    await vi.advanceTimersByTimeAsync(10_000);

    expect(document.querySelector('madeleine-popup')).toBeNull();
  });

  it('sends the impression and the click when the button of the popup is pressed', async () => {
    respondWithPopupOnce();
    const sdk = await loadSDK();
    sdk.init();
    await vi.advanceTimersByTimeAsync(5000);
    const action = document
      .querySelector('madeleine-popup')!
      .shadowRoot!.querySelector('a')!;
    // Keep the test page from navigating to the link target.
    action.addEventListener('click', event => event.preventDefault());

    action.click();
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentEvents()).toEqual([
      ['page_view /items'],
      ['popup_impression /items', 'popup_click /items'],
    ]);
  });

  it('sends events used in behavior conditions without waiting 1 second', async () => {
    fetch.mockImplementationOnce(() => {
      const response = create(CollectResponseSchema, {
        conditionEventNames: ['add_to_cart'],
      });
      return Promise.resolve(
        new Response(toBinary(CollectResponseSchema, response), {status: 200}),
      );
    });
    const sdk = await loadSDK();
    sdk.init();
    // Leave the 0.5 second send interval after sending the page view.
    await vi.advanceTimersByTimeAsync(500);

    sdk.track('add_to_cart', {item_id: '123'});
    await vi.advanceTimersByTimeAsync(0);
    sdk.track('view_item', {item_id: '123'});
    await vi.advanceTimersByTimeAsync(999);
    const sentBefore1Second = sentEvents();
    await vi.advanceTimersByTimeAsync(1);

    expect(sentBefore1Second).toEqual([
      ['page_view /items'],
      ['add_to_cart /items'],
    ]);
    expect(sentEvents()).toEqual([
      ['page_view /items'],
      ['add_to_cart /items'],
      ['view_item /items'],
    ]);
  });

  it('sends a custom event and a page view that occur in the same task in one request', async () => {
    const sdk = await loadSDK();
    sdk.init();
    // Leave the 0.5 second send interval after sending the page view.
    await vi.advanceTimersByTimeAsync(500);

    sdk.track('add_to_cart', {item_id: '123'});
    history.pushState(null, '', '/cart');
    await vi.advanceTimersByTimeAsync(0);

    expect(sentEvents()).toEqual([
      ['page_view /items'],
      ['add_to_cart /items', 'page_view /cart'],
    ]);
  });

  it('sends the user ID at the time each event occurs', async () => {
    const sdk = await loadSDK();
    sdk.init({userId: '3f8c2a91-6d4e-4b7a-9e15-0c2d8f6a1b74'});
    // Leave the 0.5 second send interval after sending the page view.
    await vi.advanceTimersByTimeAsync(500);

    sdk.track('add_to_cart', {item_id: '123'});
    sdk.setUserId();
    sdk.track('view_item', {item_id: '123'});
    await vi.advanceTimersByTimeAsync(1000);

    const userIds = fetch.mock.calls.map(([, init]) =>
      fromBinary(CollectRequestSchema, init?.body as Uint8Array).events.map(
        event => `${event.name} ${event.userId}`,
      ),
    );
    expect(userIds).toEqual([
      ['page_view 3f8c2a91-6d4e-4b7a-9e15-0c2d8f6a1b74'],
      ['add_to_cart 3f8c2a91-6d4e-4b7a-9e15-0c2d8f6a1b74', 'view_item '],
    ]);
  });

  it('does not send a custom event whose name starts with popup_', async () => {
    vi.spyOn(console, 'warn').mockImplementation(() => {});
    const sdk = await loadSDK();
    sdk.init();

    sdk.track('popup_click', {
      popup_id: '0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21',
    });
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentEvents()).toEqual([['page_view /items']]);
  });

  it('sends user properties of strings, numbers and cleared values', async () => {
    const sdk = await loadSDK();
    sdk.init();
    await vi.advanceTimersByTimeAsync(1000);

    sdk.setUserProperty('plan', 'free');
    sdk.setUserProperty('points', 120);
    sdk.setUserProperty('registered_at', new Date('2026-12-01T09:00:00+09:00'));
    sdk.setUserProperty('canceled_at', new Date('unknown'));
    sdk.setUserProperty('coupon', null);
    await vi.advanceTimersByTimeAsync(500);

    const sent = fromBinary(
      CollectRequestSchema,
      fetch.mock.calls[1][1]?.body as Uint8Array,
    ).userProperties.map(p => [p.name, p.value]);
    expect(sent).toEqual([
      ['plan', {case: 'stringValue', value: 'free'}],
      ['points', {case: 'numberValue', value: 120}],
      ['registered_at', {case: 'timeValueMs', value: 1796083200000n}],
      ['coupon', {case: undefined}],
    ]);
  });

  it('sends a page view with only the allowed query parameters', async () => {
    const sdk = await loadSDK();

    sdk.init({queryParams: ['id']});
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentEvents()).toEqual([['page_view /items?id=123']]);
  });

  it('sends the events left unsent on the previous page', async () => {
    saveEvents([createEvent('add_to_cart', {}, '/items')]);
    const sdk = await loadSDK();

    sdk.init();
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentEvents()).toEqual([['add_to_cart /items', 'page_view /items']]);
  });

  it('sends the events right away when the tab becomes hidden', async () => {
    const sdk = await loadSDK();
    sdk.init();
    sdk.track('add_to_cart');

    vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('hidden');
    document.dispatchEvent(new Event('visibilitychange'));

    expect(sentEvents()).toEqual([['page_view /items', 'add_to_cart /items']]);
  });

  it('sends a page view when the page is restored from the bfcache', async () => {
    const sdk = await loadSDK();
    sdk.init();
    await vi.advanceTimersByTimeAsync(1000);

    restoreFromBFCache();
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentEvents()).toEqual([['page_view /items'], ['page_view /items']]);
  });

  it('keeps the events left unsent on the next page after restoring from the bfcache', async () => {
    const sdk = await loadSDK();
    sdk.init();
    await vi.advanceTimersByTimeAsync(1000);
    saveEvents([createEvent('add_to_cart', {}, '/cart')]);

    restoreFromBFCache();
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentEvents()).toEqual([
      ['page_view /items'],
      ['add_to_cart /cart', 'page_view /items'],
    ]);
  });

  it('does not show the popup when the suppression starts before init', async () => {
    vi.spyOn(console, 'info').mockImplementation(() => {});
    respondWithPopupOnce();
    const sdk = await loadSDK();

    sdk.startPopupSuppression('tie_up_page');
    sdk.init();
    await vi.advanceTimersByTimeAsync(10_000);

    expect(document.querySelector('madeleine-popup')).toBeNull();
  });

  it('keeps suppressing popups when the page changes by pushState', async () => {
    vi.spyOn(console, 'info').mockImplementation(() => {});
    const sdk = await loadSDK();
    sdk.init();
    await vi.advanceTimersByTimeAsync(1000);

    sdk.startPopupSuppression('tie_up_page');
    respondWithPopupOnce();
    history.pushState(null, '', '/cart');
    await vi.advanceTimersByTimeAsync(10_000);

    expect(document.querySelector('madeleine-popup')).toBeNull();
  });

  it('keeps suppressing popups when the page is restored from the bfcache', async () => {
    vi.spyOn(console, 'info').mockImplementation(() => {});
    const sdk = await loadSDK();
    sdk.init();
    await vi.advanceTimersByTimeAsync(1000);

    sdk.startPopupSuppression('tie_up_page');
    respondWithPopupOnce();
    restoreFromBFCache();
    await vi.advanceTimersByTimeAsync(10_000);

    expect(document.querySelector('madeleine-popup')).toBeNull();
  });
});

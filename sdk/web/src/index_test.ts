import {fromBinary} from '@bufbuild/protobuf';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event.js';
import {CollectRequestSchema} from './gen/madeleine/v1/collect_pb.js';
import {saveEvents} from './storage.js';

describe('init', () => {
  const fetch = vi.fn<typeof globalThis.fetch>();
  const {pushState, replaceState} = history;

  /** 各リクエストで送ったイベントの名前と URL を返す。 */
  function sentEvents(): string[][] {
    return fetch.mock.calls.map(([, init]) =>
      fromBinary(CollectRequestSchema, init?.body as Uint8Array).events.map(
        event => `${event.name} ${event.url}`,
      ),
    );
  }

  /** SDK のモジュールを、ページを新しく読み込んだときと同じ状態で読み込む。 */
  async function loadSDK() {
    vi.resetModules();
    return import('./index');
  }

  /** ブラウザが bfcache からページを復元したときと同じ pageshow イベントを発生させる。 */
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
    // 次のテストで読み込む SDK だけがイベントを受け取るように、このテストの SDK のリスナーを外す。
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
});

import {fromBinary} from '@bufbuild/protobuf';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event';
import {CollectRequestSchema} from './gen/madeleine/v1/collect_pb';
import {EventQueue} from './queue';
import {loadEvents} from './storage';

describe('EventQueue', () => {
  const fetch = vi.fn<typeof globalThis.fetch>();

  /** 各リクエストで送ったイベントの名前を返す。 */
  function sentNames(): string[][] {
    return fetch.mock.calls.map(([, init]) =>
      fromBinary(CollectRequestSchema, init?.body as Uint8Array).events.map(
        event => event.name,
      ),
    );
  }

  /** fetch の次の呼び出しが、返した関数を呼ぶまでレスポンスを返さないようにする。 */
  function deferResponse(): (response: Response) => void {
    let respond: (response: Response) => void = () => {};
    fetch.mockReturnValueOnce(
      new Promise(resolve => {
        respond = resolve;
      }),
    );
    return response => respond(response);
  }

  beforeEach(() => {
    vi.useFakeTimers();
    fetch.mockReset();
    fetch.mockResolvedValue(new Response(null, {status: 204}));
    vi.stubGlobal('fetch', fetch);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    sessionStorage.clear();
  });

  it('sends the events added within 1 second in one request', async () => {
    const queue = new EventQueue();
    for (let i = 0; i < 5; i++) {
      queue.add(createEvent(`event_${i}`, {}, '/items/123'));
    }

    await vi.advanceTimersByTimeAsync(999);
    expect(fetch).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(1);

    expect(sentNames()).toEqual([
      ['event_0', 'event_1', 'event_2', 'event_3', 'event_4'],
    ]);
    expect(fetch).toHaveBeenCalledWith(
      '/madeleine/v1/events',
      expect.objectContaining({method: 'POST', keepalive: true}),
    );
  });

  it('sends the events right away on flush', () => {
    const queue = new EventQueue();
    queue.add(createEvent('add_to_cart', {}, '/items/123'));

    queue.flush();

    expect(sentNames()).toEqual([['add_to_cart']]);
  });

  it('removes the events after the server accepts them', async () => {
    const queue = new EventQueue();
    queue.add(createEvent('add_to_cart', {}, '/items/123'));

    await vi.advanceTimersByTimeAsync(1000);

    expect(loadEvents()).toEqual([]);
  });

  it.each([
    {
      name: 'the server returns 503',
      respond: () => Promise.resolve(new Response(null, {status: 503})),
    },
    {
      name: 'the request fails',
      respond: () => Promise.reject(new TypeError('Failed to fetch')),
    },
  ])('keeps the events when $name', async ({respond}) => {
    fetch.mockImplementation(respond);
    const queue = new EventQueue();
    const event = createEvent('add_to_cart', {}, '/items/123');
    queue.add(event);

    await vi.advanceTimersByTimeAsync(1000);

    expect(loadEvents()).toEqual([event]);
  });

  it('keeps each request body within 64 KiB', async () => {
    const queue = new EventQueue();
    const names = Array.from({length: 100}, (_, i) => `event_${i}`);
    for (const name of names) {
      queue.add(createEvent(name, {note: 'x'.repeat(1000)}, '/items/123'));
    }

    await vi.advanceTimersByTimeAsync(10_000);

    for (const [, init] of fetch.mock.calls) {
      expect((init?.body as Uint8Array).length).toBeLessThanOrEqual(64 * 1024);
    }
    expect(fetch.mock.calls.length).toBeGreaterThan(1);
    expect(sentNames().flat()).toEqual(names);
  });

  it('drops an event that alone exceeds 64 KiB', async () => {
    const queue = new EventQueue();
    queue.add(
      createEvent('too_large', {note: 'x'.repeat(64 * 1024)}, '/items/123'),
    );
    queue.add(createEvent('add_to_cart', {}, '/items/123'));

    await vi.advanceTimersByTimeAsync(1000);

    expect(sentNames()).toEqual([['add_to_cart']]);
    expect(loadEvents()).toEqual([]);
  });

  it('waits for the first response before sending more events', async () => {
    const respond = deferResponse();
    const queue = new EventQueue();
    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);
    expect(sentNames()).toEqual([['page_view']]);
    respond(new Response(null, {status: 204}));
    await vi.advanceTimersByTimeAsync(0);

    expect(sentNames()).toEqual([['page_view'], ['add_to_cart']]);
  });

  it('sends without waiting after the first response', async () => {
    const queue = new EventQueue();
    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);
    fetch.mockReturnValue(new Promise(() => {}));

    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    queue.flush();
    queue.add(createEvent('purchase', {}, '/items/123'));
    queue.flush();

    expect(sentNames()).toEqual([['page_view'], ['add_to_cart'], ['purchase']]);
  });

  it('sends the waiting events with the next send after the first send fails', async () => {
    const respond = deferResponse();
    const queue = new EventQueue();
    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);
    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    respond(new Response(null, {status: 503}));
    await vi.advanceTimersByTimeAsync(0);
    expect(sentNames()).toEqual([['page_view']]);
    queue.add(createEvent('purchase', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentNames()).toEqual([
      ['page_view'],
      ['page_view', 'add_to_cart', 'purchase'],
    ]);
  });
});

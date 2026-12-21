import {create, fromBinary, toBinary} from '@bufbuild/protobuf';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event.js';
import {
  CollectRequestSchema,
  CollectResponseSchema,
  EventSchema,
  UserPropertySchema,
} from './gen/madeleine/v1/collect_pb.js';
import {EventQueue} from './queue.js';
import {
  loadEvents,
  loadUserProperties,
  saveEvents,
  saveUserProperties,
} from './storage.js';

describe('EventQueue', () => {
  const fetch = vi.fn<typeof globalThis.fetch>();

  /** Returns the names of the events sent in each request. */
  function sentNames(): string[][] {
    return fetch.mock.calls.map(([, init]) =>
      fromBinary(CollectRequestSchema, init?.body as Uint8Array).events.map(
        event => event.name,
      ),
    );
  }

  /** Creates a function that returns a response with the given status code. */
  function status(code: number, headers: Record<string, string> = {}) {
    return () => Promise.resolve(new Response(null, {status: code, headers}));
  }

  /** Makes the next call to fetch withhold its response until the returned function is called. */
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
    fetch.mockImplementation(status(200));
    vi.stubGlobal('fetch', fetch);
    // Fix the retry interval at the upper end of the random range.
    vi.spyOn(Math, 'random').mockReturnValue(1);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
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

  it('sends an event added without waiting at the end of the task together with the other events', async () => {
    const queue = new EventQueue();
    queue.add(createEvent('view_item', {}, '/items/123'));
    queue.addWithoutWaiting(createEvent('add_to_cart', {}, '/items/123'));
    queue.add(createEvent('view_cart', {}, '/items/123'));

    await vi.advanceTimersByTimeAsync(0);

    expect(sentNames()).toEqual([['view_item', 'add_to_cart', 'view_cart']]);
  });

  it('waits for the resend to send an event added without waiting', async () => {
    fetch.mockImplementationOnce(status(503));
    const queue = new EventQueue();
    queue.addWithoutWaiting(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(0);

    queue.addWithoutWaiting(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(999);
    const sentBeforeResend = sentNames();
    await vi.advanceTimersByTimeAsync(1);

    expect(sentBeforeResend).toEqual([['page_view']]);
    expect(sentNames()).toEqual([['page_view'], ['page_view', 'add_to_cart']]);
  });

  it('waits 0.5 seconds after the previous send to send an event added without waiting', async () => {
    const queue = new EventQueue();
    queue.addWithoutWaiting(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(0);

    queue.addWithoutWaiting(createEvent('add_to_cart', {}, '/items/123'));
    queue.add(createEvent('view_item', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(499);
    const sentBefore = sentNames();
    await vi.advanceTimersByTimeAsync(1);

    expect(sentBefore).toEqual([['page_view']]);
    expect(sentNames()).toEqual([['page_view'], ['add_to_cart', 'view_item']]);
  });

  it('keeps 0.5 seconds between sends across pages in the same tab', async () => {
    new EventQueue().addWithoutWaiting(
      createEvent('page_view', {}, '/items/123'),
    );
    await vi.advanceTimersByTimeAsync(100);

    // Opening the next page in the same tab makes the SDK create a new EventQueue.
    new EventQueue().addWithoutWaiting(createEvent('page_view', {}, '/cart'));
    await vi.advanceTimersByTimeAsync(399);
    const sentBefore = sentNames();
    await vi.advanceTimersByTimeAsync(1);

    expect(sentBefore).toEqual([['page_view']]);
    expect(sentNames()).toEqual([['page_view'], ['page_view']]);
  });

  it('waits 0.5 seconds after the previous send to resend', async () => {
    vi.mocked(Math.random).mockReturnValue(0.25);
    fetch.mockImplementationOnce(status(503));
    const queue = new EventQueue();
    queue.addWithoutWaiting(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(0);

    await vi.advanceTimersByTimeAsync(499);
    const callsBefore = fetch.mock.calls.length;
    await vi.advanceTimersByTimeAsync(1);

    expect(callsBefore).toBe(1);
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it('sends right away on flush within 0.5 seconds of the previous send', async () => {
    const queue = new EventQueue();
    queue.addWithoutWaiting(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(0);
    queue.add(createEvent('add_to_cart', {}, '/items/123'));

    queue.flush();

    expect(sentNames()).toEqual([['page_view'], ['add_to_cart']]);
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
    {name: 'the server returns 408', respond: status(408)},
    {name: 'the server returns 429', respond: status(429)},
    {name: 'the server returns 500', respond: status(500)},
    {name: 'the server returns 503', respond: status(503)},
    {
      name: 'the request fails',
      respond: () => Promise.reject(new TypeError('Failed to fetch')),
    },
  ])('keeps and resends the events when $name', async ({respond}) => {
    fetch.mockImplementationOnce(respond);
    const queue = new EventQueue();
    const event = createEvent('add_to_cart', {}, '/items/123');
    queue.add(event);

    await vi.advanceTimersByTimeAsync(1000);
    expect(loadEvents()).toEqual([event]);
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentNames()).toEqual([['add_to_cart'], ['add_to_cart']]);
    expect(loadEvents()).toEqual([]);
  });

  it.each([400, 404, 413])(
    'drops the events without resending when the server returns %i',
    async code => {
      fetch.mockImplementationOnce(status(code));
      const queue = new EventQueue();
      queue.add(createEvent('add_to_cart', {}, '/items/123'));

      await vi.advanceTimersByTimeAsync(60_000);

      expect(sentNames()).toEqual([['add_to_cart']]);
      expect(loadEvents()).toEqual([]);
    },
  );

  it('doubles the interval between resends', async () => {
    fetch
      .mockImplementationOnce(status(503))
      .mockImplementationOnce(status(503))
      .mockImplementationOnce(status(503));
    const queue = new EventQueue();
    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    for (const [calls, delayMs] of [
      [1, 1000],
      [2, 2000],
      [3, 4000],
    ]) {
      await vi.advanceTimersByTimeAsync(delayMs - 1);
      expect(fetch).toHaveBeenCalledTimes(calls);
      await vi.advanceTimersByTimeAsync(1);
      expect(fetch).toHaveBeenCalledTimes(calls + 1);
    }
  });

  it('starts the interval over after a successful send', async () => {
    fetch
      .mockImplementationOnce(status(503))
      .mockImplementationOnce(status(200))
      .mockImplementationOnce(status(503));
    const queue = new EventQueue();
    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(2000);
    expect(fetch).toHaveBeenCalledTimes(2);

    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);
    await vi.advanceTimersByTimeAsync(999);
    expect(fetch).toHaveBeenCalledTimes(3);
    await vi.advanceTimersByTimeAsync(1);

    expect(fetch).toHaveBeenCalledTimes(4);
  });

  it('keeps the interval between resends within 60 seconds', async () => {
    fetch.mockImplementation(status(503));
    const queue = new EventQueue();
    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    // The intervals of the first 6 retries are 1, 2, 4, 8, 16 and 32 seconds, 63 seconds in total.
    await vi.advanceTimersByTimeAsync(63_000);
    expect(fetch).toHaveBeenCalledTimes(7);
    await vi.advanceTimersByTimeAsync(59_999);
    expect(fetch).toHaveBeenCalledTimes(7);
    await vi.advanceTimersByTimeAsync(1);

    expect(fetch).toHaveBeenCalledTimes(8);
  });

  it('applies full jitter to the interval between resends', async () => {
    vi.mocked(Math.random).mockReturnValue(0.75);
    fetch.mockImplementationOnce(status(503));
    const queue = new EventQueue();
    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    await vi.advanceTimersByTimeAsync(749);
    expect(fetch).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(1);

    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it('waits as long as Retry-After asks before resending', async () => {
    fetch.mockImplementationOnce(status(503, {'Retry-After': '5'}));
    const queue = new EventQueue();
    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(4999);
    expect(sentNames()).toEqual([['page_view']]);
    await vi.advanceTimersByTimeAsync(1);

    expect(sentNames()).toEqual([['page_view'], ['page_view', 'add_to_cart']]);
  });

  it('drops events more than 10 minutes old', async () => {
    saveEvents([createEvent('page_view', {}, '/items/123')]);
    vi.advanceTimersByTime(10 * 60 * 1000 + 1);
    const queue = new EventQueue();
    queue.add(createEvent('add_to_cart', {}, '/items/123'));

    await vi.advanceTimersByTimeAsync(1000);

    expect(sentNames()).toEqual([['add_to_cart']]);
    expect(loadEvents()).toEqual([]);
  });

  it('sends the events saved by another page after reload', async () => {
    const queue = new EventQueue();
    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);
    saveEvents([createEvent('add_to_cart', {}, '/cart')]);

    queue.reload();
    queue.flush();

    expect(sentNames()).toEqual([['page_view'], ['add_to_cart']]);
  });

  it('keeps the events in memory on reload when sessionStorage is unavailable', () => {
    const queue = new EventQueue();
    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    vi.spyOn(window, 'sessionStorage', 'get').mockImplementation(() => {
      throw new DOMException('The operation is insecure.', 'SecurityError');
    });

    queue.reload();
    queue.flush();

    expect(sentNames()).toEqual([['add_to_cart']]);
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

  /** Returns the names and values of the user properties sent in each request. */
  function sentProperties(): [string, unknown][][] {
    return fetch.mock.calls.map(([, init]) =>
      fromBinary(
        CollectRequestSchema,
        init?.body as Uint8Array,
      ).userProperties.map(p => [p.name, p.value.value]),
    );
  }

  function plan(value: string) {
    return create(UserPropertySchema, {
      name: 'plan',
      value: {case: 'stringValue', value},
      setAtMs: BigInt(Date.now()),
    });
  }

  it('sends a user property at the end of the task without events', async () => {
    const queue = new EventQueue();
    queue.setUserProperty(plan('free'));

    await vi.advanceTimersByTimeAsync(0);

    expect(sentProperties()).toEqual([[['plan', 'free']]]);
    expect(sentNames()).toEqual([[]]);
  });

  it('sends only the last of the user properties of the same name set in one task', async () => {
    const queue = new EventQueue();
    queue.setUserProperty(plan('free'));
    queue.setUserProperty(plan('premium'));

    await vi.advanceTimersByTimeAsync(0);

    expect(sentProperties()).toEqual([[['plan', 'premium']]]);
  });

  it('keeps and resends a user property until the server accepts it', async () => {
    fetch.mockImplementationOnce(status(503));
    const queue = new EventQueue();
    const property = plan('free');
    queue.setUserProperty(property);

    await vi.advanceTimersByTimeAsync(0);
    expect(loadUserProperties()).toEqual([property]);
    await vi.advanceTimersByTimeAsync(1000);

    expect(sentProperties()).toEqual([[['plan', 'free']], [['plan', 'free']]]);
    expect(loadUserProperties()).toEqual([]);
  });

  it('sends the user properties saved by another page after reload', async () => {
    const queue = new EventQueue();
    saveUserProperties([plan('free')]);

    queue.reload();
    queue.flush();

    expect(sentProperties()).toEqual([[['plan', 'free']]]);
  });

  it('waits for the first response to a user property before sending events', async () => {
    const respond = deferResponse();
    const queue = new EventQueue();
    queue.setUserProperty(plan('free'));
    await vi.advanceTimersByTimeAsync(0);

    queue.add(createEvent('add_to_cart', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);
    expect(sentNames()).toEqual([[]]);
    respond(new Response(null, {status: 200}));
    await vi.advanceTimersByTimeAsync(500);

    expect(sentNames()).toEqual([[], ['add_to_cart']]);
  });

  it('sends the language that the user prefers most', async () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('ja-JP');
    const queue = new EventQueue();
    queue.add(createEvent('page_view', {}, '/items/123'));

    await vi.advanceTimersByTimeAsync(1000);

    const sent = fromBinary(
      CollectRequestSchema,
      fetch.mock.calls[0][1]?.body as Uint8Array,
    );
    expect(sent.language).toBe('ja-JP');
  });

  it('counts the language in the 64 KiB of a request', async () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('ja-JP');
    // 11 bytes of sent_at_ms and this event fill 64 KiB less 3 bytes, so the 7 bytes of the language field do not fit.
    let note = 'x'.repeat(64 * 1024 - 200);
    // The field of an event takes 1 byte of tag and 3 bytes of length in addition to the event.
    const fieldBytes = (n: string) => {
      const length = toBinary(
        EventSchema,
        createEvent('too_large', {note: n}, '/items/123'),
      ).length;
      return 1 + 3 + length;
    };
    note += 'x'.repeat(64 * 1024 - 11 - 3 - fieldBytes(note));
    const queue = new EventQueue();
    queue.add(createEvent('too_large', {note}, '/items/123'));
    queue.add(createEvent('add_to_cart', {}, '/items/123'));

    await vi.advanceTimersByTimeAsync(1000);

    expect(sentNames()).toEqual([['add_to_cart']]);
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

  it('passes a CollectResponse without decisions to onResponse when the body is empty', async () => {
    fetch.mockResolvedValueOnce(new Response(new Uint8Array(0), {status: 200}));
    const onResponse = vi.fn();
    const queue = new EventQueue(onResponse);
    const want = create(CollectResponseSchema);

    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    expect(onResponse.mock.calls).toEqual([[want]]);
  });

  it('passes the decisions in the body to onResponse', async () => {
    const want = create(CollectResponseSchema, {
      decisions: [
        {
          eventId: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
          popup: {
            popupId: '0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21',
            headline: 'Year-end sale now on',
            buttonLabel: 'See the sale',
            buttonUrl: 'https://www.example.com/sale',
          },
          delayMs: 5000,
        },
      ],
    });
    fetch.mockResolvedValueOnce(
      new Response(toBinary(CollectResponseSchema, want), {status: 200}),
    );
    const onResponse = vi.fn();
    const queue = new EventQueue(onResponse);

    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    expect(onResponse.mock.calls).toEqual([[want]]);
  });

  it.each([
    {name: 'the server returns 400', respond: status(400)},
    {name: 'the server returns 503', respond: status(503)},
    {
      name: 'the body is not a CollectResponse',
      respond: () =>
        Promise.resolve(
          new Response('not a protocol buffers message', {status: 200}),
        ),
    },
  ])('does not call onResponse when $name', async ({respond}) => {
    fetch.mockImplementationOnce(respond);
    const onResponse = vi.fn();
    const queue = new EventQueue(onResponse);

    queue.add(createEvent('page_view', {}, '/items/123'));
    await vi.advanceTimersByTimeAsync(1000);

    expect(onResponse).not.toHaveBeenCalled();
  });

  it('drops the events without resending when the body is not a CollectResponse', async () => {
    fetch.mockResolvedValueOnce(
      new Response('not a protocol buffers message', {status: 200}),
    );
    const queue = new EventQueue();
    queue.add(createEvent('page_view', {}, '/items/123'));

    await vi.advanceTimersByTimeAsync(60_000);

    expect(sentNames()).toEqual([['page_view']]);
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
    respond(new Response(null, {status: 200}));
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

  it('resends the first events together with the waiting events after the first send fails', async () => {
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

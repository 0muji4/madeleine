import {afterEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event.js';
import {loadEvents, saveEvents} from './storage.js';

describe('storage', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    sessionStorage.clear();
  });

  it('loads the events saved on the previous page', () => {
    const events = [
      createEvent('page_view', {}, '/items/123'),
      createEvent(
        'add_to_cart',
        {item_id: '123', quantity: 2, price: 29.8, gift: true},
        '/items/123',
      ),
    ];

    saveEvents(events);

    expect(loadEvents()).toEqual(events);
  });

  it('loads no events when nothing is saved', () => {
    expect(loadEvents()).toEqual([]);
  });

  it.each([
    {name: 'is not JSON', saved: '[{'},
    {name: 'is not a list of events', saved: '[1]'},
  ])('loads no events when the saved value $name', ({saved}) => {
    sessionStorage.setItem('madeleine_events', saved);

    expect(loadEvents()).toEqual([]);
  });

  it('keeps working when sessionStorage is unavailable', () => {
    const event = createEvent('page_view', {}, '/items/123');
    saveEvents([event]);
    vi.spyOn(window, 'sessionStorage', 'get').mockImplementation(() => {
      throw new DOMException('The operation is insecure.', 'SecurityError');
    });

    expect(loadEvents()).toBeUndefined();
    expect(() => saveEvents([event])).not.toThrow();
  });

  it('keeps the saved events when sessionStorage is full', () => {
    const saved = createEvent('page_view', {}, '/items/123');
    saveEvents([saved]);
    vi.spyOn(sessionStorage, 'setItem').mockImplementation(() => {
      throw new DOMException(
        'The quota has been exceeded.',
        'QuotaExceededError',
      );
    });

    expect(() =>
      saveEvents([saved, createEvent('page_view', {}, '/items/456')]),
    ).not.toThrow();
    expect(loadEvents()).toEqual([saved]);
  });
});

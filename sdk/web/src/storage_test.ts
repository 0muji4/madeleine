import {afterEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event.js';
import {
  loadConditionEventNames,
  loadEvents,
  loadShownPopups,
  saveConditionEventNames,
  saveEvents,
  saveShownPopups,
} from './storage.js';

describe('storage', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    sessionStorage.clear();
    localStorage.clear();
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
    vi.spyOn(sessionStorage, 'setItem').mockImplementationOnce(() => {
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

  it('loads the display times of the popups shown in this tab', () => {
    const shown = {'0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21': 1796094000000};

    saveShownPopups(shown);

    expect(loadShownPopups()).toEqual(shown);
  });

  it.each([
    {name: 'nothing is saved', saved: null},
    {name: 'the saved value is not JSON', saved: '[{'},
  ])('loads no shown popups when $name', ({saved}) => {
    if (saved !== null) {
      sessionStorage.setItem('madeleine_shown_popup_times', saved);
    }

    expect(loadShownPopups()).toEqual({});
  });

  it('loads no shown popups and saves nothing when sessionStorage is unavailable', () => {
    vi.spyOn(window, 'sessionStorage', 'get').mockImplementation(() => {
      throw new DOMException('The operation is insecure.', 'SecurityError');
    });

    expect(loadShownPopups()).toEqual({});
    expect(() =>
      saveShownPopups({'0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21': 1796094000000}),
    ).not.toThrow();
  });

  it('loads the condition event names saved in another tab', () => {
    const names = ['add_to_cart', 'view_item'];
    saveConditionEventNames(names);
    // sessionStorage is separate for each tab, so clearing sessionStorage reproduces another tab.
    sessionStorage.clear();

    expect(loadConditionEventNames()).toEqual(names);
  });

  it.each([
    {name: 'nothing is saved', saved: null},
    {name: 'the saved value is not JSON', saved: '[{'},
  ])('loads no condition event names when $name', ({saved}) => {
    if (saved !== null) {
      localStorage.setItem('madeleine_condition_event_names', saved);
    }

    expect(loadConditionEventNames()).toEqual([]);
  });

  it('loads no condition event names and saves nothing when localStorage is unavailable', () => {
    vi.spyOn(window, 'localStorage', 'get').mockImplementation(() => {
      throw new DOMException('The operation is insecure.', 'SecurityError');
    });

    expect(loadConditionEventNames()).toEqual([]);
    expect(() => saveConditionEventNames(['add_to_cart'])).not.toThrow();
  });
});

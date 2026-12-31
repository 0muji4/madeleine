import {create} from '@bufbuild/protobuf';
import {readFileSync} from 'node:fs';
import {dirname, join} from 'node:path';
import {fileURLToPath} from 'node:url';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event.js';
import {
  CollectResponseSchema,
  type CollectResponse,
  type Event,
} from './gen/madeleine/v1/collect_pb.js';
import {PopupScheduler} from './popup.js';

describe('PopupScheduler', () => {
  /** Returns a response in which the delivery server decided the year-end sale popup without behavior conditions for pageView. */
  function responseFor(pageView: Event): CollectResponse {
    return create(CollectResponseSchema, {
      decisions: [
        {
          eventId: pageView.eventId,
          delayMs: 5000,
          popup: {
            popupId: '0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21',
            headline: 'Year-end sale now on',
            body: '10% off everything. Until December 31.',
            imageUrl: '/madeleine/images/sale',
            buttonLabel: 'Shop the sale',
            buttonUrl: '/sale',
          },
        },
      ],
    });
  }

  /** Returns a response in which the delivery server decided the coupon popup with behavior conditions for trigger. */
  function couponFor(trigger: Event): CollectResponse {
    return create(CollectResponseSchema, {
      decisions: [
        {
          eventId: trigger.eventId,
          delayMs: 0,
          popup: {
            popupId: '0193b6e3-1c2d-4e5f-8a9b-0c1d2e3f4a5b',
            headline: 'A coupon for the items in your cart',
            buttonLabel: 'Get the coupon',
            buttonUrl: '/coupons/cart',
          },
        },
      ],
    });
  }

  /** Returns a response in which the delivery server decided the coupon popup for trigger and held it out for the user. */
  function heldOutCouponFor(trigger: Event): CollectResponse {
    return create(CollectResponseSchema, {
      decisions: [
        {
          eventId: trigger.eventId,
          delayMs: 0,
          popup: {popupId: '0193b6e3-1c2d-4e5f-8a9b-0c1d2e3f4a5b'},
          holdout: true,
        },
      ],
    });
  }

  /** Returns the Shadow DOM of the shown popups. */
  function shownPopups(): ShadowRoot[] {
    return [...document.querySelectorAll('madeleine-popup')].map(
      host => host.shadowRoot!,
    );
  }

  beforeEach(() => {
    vi.useFakeTimers();
    vi.spyOn(console, 'info').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    document.body.replaceChildren();
    document.head.replaceChildren();
    sessionStorage.clear();
  });

  it('shows the popup 5 seconds after the page view when the decision arrives in 1 second', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);

    await vi.advanceTimersByTimeAsync(1000);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(3999);
    expect(shownPopups()).toHaveLength(0);
    await vi.advanceTimersByTimeAsync(1);

    expect(shownPopups()).toHaveLength(1);
  });

  it('shows the popup right away when the decision arrives after 5 seconds', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);

    await vi.advanceTimersByTimeAsync(6000);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(0);

    expect(shownPopups()).toHaveLength(1);
  });

  // CI runs only the tests of the side that a change modifies, so preview_test.go also compares the two.
  it('shows the popup with the CSS of the preview on the operator pages', async () => {
    const popupCss = readFileSync(
      join(
        dirname(fileURLToPath(import.meta.url)),
        '../../../internal/popup/popup.css',
      ),
      'utf8',
    );
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);

    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);

    expect(shownPopups()[0].querySelector('style')!.textContent).toBe(
      `\n${popupCss}`,
    );
  });

  it('drops the popup when the user moves to another page within 5 seconds', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const first = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(first);
    await vi.advanceTimersByTimeAsync(1000);
    scheduler.receive(responseFor(first));

    await vi.advanceTimersByTimeAsync(2000);
    scheduler.eventOccurred(createEvent('page_view', {}, '/cart'));
    await vi.advanceTimersByTimeAsync(10_000);

    expect(shownPopups()).toHaveLength(0);
  });

  it('drops the popup decided for a page the user has left', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const first = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(first);
    scheduler.eventOccurred(createEvent('page_view', {}, '/cart'));

    scheduler.receive(responseFor(first));
    await vi.advanceTimersByTimeAsync(10_000);

    expect(shownPopups()).toHaveLength(0);
  });

  it('shows a popup with no delay as soon as it arrives', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    scheduler.eventOccurred(createEvent('page_view', {}, '/items/123'));
    const addToCart = createEvent('add_to_cart', {}, '/items/123');
    scheduler.eventOccurred(addToCart);

    await vi.advanceTimersByTimeAsync(300);
    scheduler.receive(couponFor(addToCart));
    await vi.advanceTimersByTimeAsync(0);

    expect(shownPopups()).toHaveLength(1);
  });

  it('shows only the popup with no delay when it arrives while another waits for 5 seconds', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);
    await vi.advanceTimersByTimeAsync(1000);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(1000);
    const addToCart = createEvent('add_to_cart', {}, '/items/123');
    scheduler.eventOccurred(addToCart);

    await vi.advanceTimersByTimeAsync(300);
    scheduler.receive(couponFor(addToCart));
    await vi.advanceTimersByTimeAsync(10_000);

    expect(
      shownPopups().map(root => root.querySelector('h2')?.textContent),
    ).toEqual(['A coupon for the items in your cart']);
  });

  it('drops a popup that arrives after another is shown on the page', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);
    const addToCart = createEvent('add_to_cart', {}, '/items/123');
    scheduler.eventOccurred(addToCart);
    scheduler.receive(couponFor(addToCart));
    await vi.advanceTimersByTimeAsync(1000);

    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(10_000);

    expect(
      shownPopups().map(root => root.querySelector('h2')?.textContent),
    ).toEqual(['A coupon for the items in your cart']);
  });

  it('shows a popup on the next page after another is shown', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    scheduler.eventOccurred(createEvent('page_view', {}, '/items/123'));
    const addToCart = createEvent('add_to_cart', {}, '/items/123');
    scheduler.eventOccurred(addToCart);
    scheduler.receive(couponFor(addToCart));
    await vi.advanceTimersByTimeAsync(1000);

    const pageView = createEvent('page_view', {}, '/cart');
    scheduler.eventOccurred(pageView);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);

    expect(
      shownPopups().map(root => root.querySelector('h2')?.textContent),
    ).toEqual(['A coupon for the items in your cart', 'Year-end sale now on']);
  });

  it.each([
    {name: 'before the popup is shown', secondAtMs: 2000},
    {name: 'after the popup is shown', secondAtMs: 6000},
  ])(
    'shows one popup for a page view when the decision arrives again $name',
    async ({secondAtMs}) => {
      const scheduler = new PopupScheduler(vi.fn());
      const pageView = createEvent('page_view', {}, '/items/123');
      scheduler.eventOccurred(pageView);

      await vi.advanceTimersByTimeAsync(1000);
      scheduler.receive(responseFor(pageView));
      await vi.advanceTimersByTimeAsync(secondAtMs - 1000);
      scheduler.receive(responseFor(pageView));
      await vi.advanceTimersByTimeAsync(10_000);

      expect(shownPopups()).toHaveLength(1);
    },
  );

  it('draws the template values in a modal dialog named by the headline', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);

    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);

    const [root] = shownPopups();
    const dialog = root.querySelector('dialog')!;
    expect(dialog.open).toBe(true);
    const labelledBy = dialog.getAttribute('aria-labelledby')!;
    expect(root.getElementById(labelledBy)?.textContent).toBe(
      'Year-end sale now on',
    );
    expect(root.querySelector('p')?.textContent).toBe(
      '10% off everything. Until December 31.',
    );
    expect(root.querySelector('img')?.getAttribute('src')).toBe(
      '/madeleine/images/sale',
    );
    const action = root.querySelector('a')!;
    expect([action.textContent, action.getAttribute('href')]).toEqual([
      'Shop the sale',
      '/sale',
    ]);
    expect(root.querySelector('button')?.getAttribute('aria-label')).toBe(
      'Close',
    );
  });

  it('draws no body and no image when they are empty', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);
    const response = create(CollectResponseSchema, {
      decisions: [
        {
          eventId: pageView.eventId,
          delayMs: 5000,
          popup: {
            popupId: '0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21',
            headline: 'Year-end sale now on',
            buttonLabel: 'Shop the sale',
            buttonUrl: '/sale',
          },
        },
      ],
    });

    scheduler.receive(response);
    await vi.advanceTimersByTimeAsync(5000);

    const [root] = shownPopups();
    expect(root.querySelector('h2')?.textContent).toBe('Year-end sale now on');
    expect(root.querySelector('p')).toBeNull();
    expect(root.querySelector('img')).toBeNull();
  });

  it('keeps the CSS of the website away from the popup', async () => {
    const website = document.createElement('style');
    website.textContent = 'button, a { color: red; }';
    document.head.append(website);
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);

    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);

    const [root] = shownPopups();
    expect(getComputedStyle(root.querySelector('button')!).color).not.toBe(
      'red',
    );
    expect(getComputedStyle(root.querySelector('a')!).color).not.toBe('red');
  });

  it('removes the popup when the close button is pressed', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);

    shownPopups()[0].querySelector('button')!.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(shownPopups()).toHaveLength(0);
  });

  it('sends the impression, click and close of the popup with its ID', async () => {
    const track = vi.fn();
    const scheduler = new PopupScheduler(track);
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);
    const params = {popup_id: '0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21'};
    const want = [
      ['popup_impression', params],
      ['popup_click', params],
      ['popup_close', params],
    ];

    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);
    const [root] = shownPopups();
    const action = root.querySelector('a')!;
    // Keep the test page from navigating to the link target.
    action.addEventListener('click', event => event.preventDefault());
    action.click();
    root.querySelector('button')!.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(track.mock.calls).toEqual(want);
  });

  it('sends popup_holdout instead of drawing a held-out popup', async () => {
    const track = vi.fn();
    const scheduler = new PopupScheduler(track);
    scheduler.eventOccurred(createEvent('page_view', {}, '/items/123'));
    const addToCart = createEvent('add_to_cart', {}, '/items/123');
    scheduler.eventOccurred(addToCart);
    const want = [
      ['popup_holdout', {popup_id: '0193b6e3-1c2d-4e5f-8a9b-0c1d2e3f4a5b'}],
    ];

    scheduler.receive(heldOutCouponFor(addToCart));
    await vi.advanceTimersByTimeAsync(0);

    expect(track.mock.calls).toEqual(want);
    expect(shownPopups()).toHaveLength(0);
  });

  it('drops a popup that arrives after a held-out popup on the page', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);
    const addToCart = createEvent('add_to_cart', {}, '/items/123');
    scheduler.eventOccurred(addToCart);
    scheduler.receive(heldOutCouponFor(addToCart));
    await vi.advanceTimersByTimeAsync(1000);

    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(10_000);

    expect(shownPopups()).toHaveLength(0);
  });

  it('does not send popup_holdout again on the next page of the same tab', async () => {
    const track = vi.fn();
    const scheduler = new PopupScheduler(track);
    scheduler.eventOccurred(createEvent('page_view', {}, '/items/123'));
    const first = createEvent('add_to_cart', {}, '/items/123');
    scheduler.eventOccurred(first);
    scheduler.receive(heldOutCouponFor(first));
    await vi.advanceTimersByTimeAsync(1000);

    scheduler.eventOccurred(createEvent('page_view', {}, '/items/456'));
    const second = createEvent('add_to_cart', {}, '/items/456');
    scheduler.eventOccurred(second);
    scheduler.receive(heldOutCouponFor(second));
    await vi.advanceTimersByTimeAsync(1000);

    expect(track).toHaveBeenCalledTimes(1);
  });

  it.each([
    {name: 'on the next page', reload: false},
    {name: 'after the next page load', reload: true},
  ])(
    'does not show a popup shown in the same tab again $name',
    async ({reload}) => {
      const first = new PopupScheduler(vi.fn());
      const pageView = createEvent('page_view', {}, '/items/123');
      first.eventOccurred(pageView);
      first.receive(responseFor(pageView));
      await vi.advanceTimersByTimeAsync(5000);
      shownPopups()[0].querySelector('button')!.click();
      await vi.advanceTimersByTimeAsync(0);

      const next = reload ? new PopupScheduler(vi.fn()) : first;
      const nextPageView = createEvent('page_view', {}, '/items/456');
      next.eventOccurred(nextPageView);
      next.receive(responseFor(nextPageView));
      await vi.advanceTimersByTimeAsync(10_000);

      expect(shownPopups()).toHaveLength(0);
    },
  );

  it.each([
    {
      name: 'a millisecond before 24 hours',
      waitMs: 24 * 60 * 60 * 1000 - 1,
      want: 0,
    },
    {name: 'exactly 24 hours', waitMs: 24 * 60 * 60 * 1000, want: 1},
  ])(
    'leaves a popup shown in the same tab to the delivery server after $name',
    async ({waitMs, want}) => {
      const first = new PopupScheduler(vi.fn());
      const pageView = createEvent('page_view', {}, '/items/123');
      first.eventOccurred(pageView);
      first.receive(responseFor(pageView));
      await vi.advanceTimersByTimeAsync(5000);
      shownPopups()[0].querySelector('button')!.click();
      await vi.advanceTimersByTimeAsync(waitMs);

      const next = new PopupScheduler(vi.fn());
      const nextPageView = createEvent('page_view', {}, '/items/456');
      next.eventOccurred(nextPageView);
      next.receive(responseFor(nextPageView));
      await vi.advanceTimersByTimeAsync(10_000);

      expect(shownPopups()).toHaveLength(want);
    },
  );

  it('discards the popup waiting to be shown when the suppression starts', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/home');
    scheduler.eventOccurred(pageView);
    await vi.advanceTimersByTimeAsync(1000);
    scheduler.receive(responseFor(pageView));

    await vi.advanceTimersByTimeAsync(2000);
    scheduler.startSuppression('checkout_sheet');
    await vi.advanceTimersByTimeAsync(37_000);
    scheduler.endSuppression('checkout_sheet');
    await vi.advanceTimersByTimeAsync(30_000);

    expect(shownPopups()).toHaveLength(0);
  });

  it('shows a popup discarded during the suppression on the next page', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const first = createEvent('page_view', {}, '/home');
    scheduler.eventOccurred(first);
    scheduler.startSuppression('checkout_sheet');
    scheduler.receive(responseFor(first));
    scheduler.endSuppression('checkout_sheet');

    const next = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(next);
    scheduler.receive(responseFor(next));
    await vi.advanceTimersByTimeAsync(5000);

    expect(shownPopups()).toHaveLength(1);
  });

  it('sends no popup_holdout for a held-out popup that arrives during the suppression', async () => {
    const track = vi.fn();
    const scheduler = new PopupScheduler(track);
    scheduler.eventOccurred(createEvent('page_view', {}, '/items/123'));
    const addToCart = createEvent('add_to_cart', {}, '/items/123');
    scheduler.eventOccurred(addToCart);

    scheduler.startSuppression('checkout_sheet');
    scheduler.receive(heldOutCouponFor(addToCart));
    await vi.advanceTimersByTimeAsync(10_000);

    expect(track).not.toHaveBeenCalled();
  });

  it.each([
    {
      name: 'keeps suppressing popups while another identifier remains',
      starts: ['tie_up_page', 'checkout_sheet'],
      ends: ['checkout_sheet'],
      want: 0,
    },
    {
      name: 'ends the suppression started twice with one identifier by ending it once',
      starts: ['checkout_sheet', 'checkout_sheet'],
      ends: ['checkout_sheet'],
      want: 1,
    },
  ])('$name', async ({starts, ends, want}) => {
    const scheduler = new PopupScheduler(vi.fn());
    for (const id of starts) {
      scheduler.startSuppression(id);
    }
    for (const id of ends) {
      scheduler.endSuppression(id);
    }

    const pageView = createEvent('page_view', {}, '/recipes/123');
    scheduler.eventOccurred(pageView);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);

    expect(shownPopups()).toHaveLength(want);
  });

  it('logs the identifiers that suppress popups when it discards a popup', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/recipes/123');
    scheduler.eventOccurred(pageView);
    const addToCart = createEvent('add_to_cart', {}, '/recipes/123');
    scheduler.eventOccurred(addToCart);
    const want = [
      [
        'madeleine: discarded the popup 0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21 because popups are suppressed for tie_up_page',
      ],
      [
        'madeleine: discarded the popup 0193b6e3-1c2d-4e5f-8a9b-0c1d2e3f4a5b because popups are suppressed for checkout_sheet, tie_up_page',
      ],
    ];

    scheduler.receive(responseFor(pageView));
    scheduler.startSuppression('tie_up_page');
    scheduler.startSuppression('checkout_sheet');
    scheduler.receive(couponFor(addToCart));

    expect(vi.mocked(console.info).mock.calls).toEqual(want);
  });

  it('logs nothing when the suppression starts after the popup is shown', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);

    scheduler.startSuppression('checkout_sheet');

    expect(console.info).not.toHaveBeenCalled();
  });

  it('logs nothing when the suppression starts after the user moves to another page', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.eventOccurred(pageView);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(1000);
    scheduler.eventOccurred(createEvent('page_view', {}, '/cart'));

    scheduler.startSuppression('checkout_sheet');

    expect(console.info).not.toHaveBeenCalled();
  });
});

import {create} from '@bufbuild/protobuf';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event.js';
import {
  CollectResponseSchema,
  type CollectResponse,
  type Event,
} from './gen/madeleine/v1/collect_pb.js';
import {PopupScheduler} from './popup.js';

describe('PopupScheduler', () => {
  /** 配信サーバーが pageView に年末セールのポップアップを決めたレスポンスを返す。 */
  function responseFor(pageView: Event): CollectResponse {
    return create(CollectResponseSchema, {
      decisions: [
        {
          pageViewEventId: pageView.eventId,
          popup: {
            popupId: '0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21',
            headline: '年末セール開催中',
            body: '全品10%オフ。12月31日まで。',
            imageUrl: '/madeleine/images/sale',
            buttonLabel: 'セール会場へ',
            buttonUrl: '/sale',
          },
        },
      ],
    });
  }

  /** 表示しているポップアップの Shadow DOM を返す。 */
  function shownPopups(): ShadowRoot[] {
    return [...document.querySelectorAll('madeleine-popup')].map(
      host => host.shadowRoot!,
    );
  }

  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.useRealTimers();
    document.body.replaceChildren();
    document.head.replaceChildren();
    sessionStorage.clear();
  });

  it('shows the popup 5 seconds after the page view when the decision arrives in 1 second', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.pageViewed(pageView);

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
    scheduler.pageViewed(pageView);

    await vi.advanceTimersByTimeAsync(6000);
    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(0);

    expect(shownPopups()).toHaveLength(1);
  });

  it('drops the popup when the user moves to another page within 5 seconds', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const first = createEvent('page_view', {}, '/items/123');
    scheduler.pageViewed(first);
    await vi.advanceTimersByTimeAsync(1000);
    scheduler.receive(responseFor(first));

    await vi.advanceTimersByTimeAsync(2000);
    scheduler.pageViewed(createEvent('page_view', {}, '/cart'));
    await vi.advanceTimersByTimeAsync(10_000);

    expect(shownPopups()).toHaveLength(0);
  });

  it('drops the popup decided for a page the user has left', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const first = createEvent('page_view', {}, '/items/123');
    scheduler.pageViewed(first);
    scheduler.pageViewed(createEvent('page_view', {}, '/cart'));

    scheduler.receive(responseFor(first));
    await vi.advanceTimersByTimeAsync(10_000);

    expect(shownPopups()).toHaveLength(0);
  });

  it.each([
    {name: 'before the popup is shown', secondAtMs: 2000},
    {name: 'after the popup is shown', secondAtMs: 6000},
  ])(
    'shows one popup for a page view when the decision arrives again $name',
    async ({secondAtMs}) => {
      const scheduler = new PopupScheduler(vi.fn());
      const pageView = createEvent('page_view', {}, '/items/123');
      scheduler.pageViewed(pageView);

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
    scheduler.pageViewed(pageView);

    scheduler.receive(responseFor(pageView));
    await vi.advanceTimersByTimeAsync(5000);

    const [root] = shownPopups();
    const dialog = root.querySelector('dialog')!;
    expect(dialog.open).toBe(true);
    const labelledBy = dialog.getAttribute('aria-labelledby')!;
    expect(root.getElementById(labelledBy)?.textContent).toBe(
      '年末セール開催中',
    );
    expect(root.querySelector('p')?.textContent).toBe(
      '全品10%オフ。12月31日まで。',
    );
    expect(root.querySelector('img')?.getAttribute('src')).toBe(
      '/madeleine/images/sale',
    );
    const action = root.querySelector('a')!;
    expect([action.textContent, action.getAttribute('href')]).toEqual([
      'セール会場へ',
      '/sale',
    ]);
    expect(root.querySelector('button')?.getAttribute('aria-label')).toBe(
      '閉じる',
    );
  });

  it('draws no body and no image when they are empty', async () => {
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.pageViewed(pageView);
    const response = create(CollectResponseSchema, {
      decisions: [
        {
          pageViewEventId: pageView.eventId,
          popup: {
            popupId: '0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21',
            headline: '年末セール開催中',
            buttonLabel: 'セール会場へ',
            buttonUrl: '/sale',
          },
        },
      ],
    });

    scheduler.receive(response);
    await vi.advanceTimersByTimeAsync(5000);

    const [root] = shownPopups();
    expect(root.querySelector('h2')?.textContent).toBe('年末セール開催中');
    expect(root.querySelector('p')).toBeNull();
    expect(root.querySelector('img')).toBeNull();
  });

  it('keeps the CSS of the website away from the popup', async () => {
    const website = document.createElement('style');
    website.textContent = 'button, a { color: red; }';
    document.head.append(website);
    const scheduler = new PopupScheduler(vi.fn());
    const pageView = createEvent('page_view', {}, '/items/123');
    scheduler.pageViewed(pageView);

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
    scheduler.pageViewed(pageView);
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
    scheduler.pageViewed(pageView);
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
    // テストのページがリンク先に移らないようにする。
    action.addEventListener('click', event => event.preventDefault());
    action.click();
    root.querySelector('button')!.click();
    await vi.advanceTimersByTimeAsync(0);

    expect(track.mock.calls).toEqual(want);
  });

  it.each([
    {name: 'on the next page', reload: false},
    {name: 'after the next page load', reload: true},
  ])(
    'does not show a popup shown in the same tab again $name',
    async ({reload}) => {
      const first = new PopupScheduler(vi.fn());
      const pageView = createEvent('page_view', {}, '/items/123');
      first.pageViewed(pageView);
      first.receive(responseFor(pageView));
      await vi.advanceTimersByTimeAsync(5000);
      shownPopups()[0].querySelector('button')!.click();
      await vi.advanceTimersByTimeAsync(0);

      const next = reload ? new PopupScheduler(vi.fn()) : first;
      const nextPageView = createEvent('page_view', {}, '/items/456');
      next.pageViewed(nextPageView);
      next.receive(responseFor(nextPageView));
      await vi.advanceTimersByTimeAsync(10_000);

      expect(shownPopups()).toHaveLength(0);
    },
  );
});

import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';

import {observePageViews} from './pageview.js';

describe('observePageViews', () => {
  const {pushState, replaceState} = history;

  beforeEach(() => {
    replaceState.call(history, null, '', '/items/123');
  });

  afterEach(() => {
    history.pushState = pushState;
    history.replaceState = replaceState;
  });

  it.each([
    {name: 'opening the page', navigate: async () => {}, want: 1},
    {
      name: 'changing the path',
      navigate: async () => history.pushState(null, '', '/items/456'),
      want: 2,
    },
    {
      name: 'changing the query',
      navigate: async () => history.pushState(null, '', '/items/123?color=red'),
      want: 2,
    },
    {
      name: 'changing only the fragment',
      navigate: async () => history.pushState(null, '', '/items/123#reviews'),
      want: 1,
    },
    {
      name: 'replacing the URL with the same URL',
      navigate: async () => history.replaceState(null, '', '/items/123'),
      want: 1,
    },
    {
      name: 'going back to the previous URL',
      navigate: async () => {
        history.pushState(null, '', '/items/456');
        const popped = new Promise(resolve =>
          addEventListener('popstate', resolve, {once: true}),
        );
        history.back();
        await popped;
      },
      want: 3,
    },
  ])('counts $want page views after $name', async ({navigate, want}) => {
    const onPageView = vi.fn();
    observePageViews(onPageView);

    await navigate();

    expect(onPageView).toHaveBeenCalledTimes(want);
  });
});

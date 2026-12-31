import {cleanup, fireEvent, render, screen} from '@testing-library/react';
import {createMemoryRouter} from 'react-router';
import {RouterProvider} from 'react-router/dom';
import {afterEach, describe, expect, it, vi} from 'vitest';
import type {ListedPopup} from './api.js';
import {routes} from './routes.js';

const operator = {name: 'Hanako Tanaka'};

const webPopup: ListedPopup = {
  id: '1',
  headline: 'Year-end sale now on',
  path: '/items/',
  path_match: 'prefix',
  ios_screen: '',
  android_screen: '',
  starts_at: '2026-12-20T00:00',
  ends_at: '2026-12-31T23:59',
  registered_at: '2026-12-19T10:00',
  redisplay_days: 0,
  priority: 'Medium',
  audience: 'Every user',
  holdout_percent: 0,
};

/** Makes the delivery server return the response for each path, and 401 for the others. */
function serve(responses: Record<string, Response>) {
  vi.stubGlobal('fetch', async (path: string) => {
    return responses[path]?.clone() ?? new Response('', {status: 401});
  });
}

function open(path: string) {
  render(
    <RouterProvider
      router={createMemoryRouter(routes, {initialEntries: [path]})}
    />,
  );
}

/** Opens the list of popups and returns the text of each cell in the row below the headers. */
async function openList(popups: ListedPopup[]): Promise<(string | null)[]> {
  serve({
    '/api/operator': Response.json(operator),
    '/api/popups': Response.json(popups),
  });
  open('/popups');
  await screen.findByRole('table');
  return screen.getAllByRole('cell').map(cell => cell.textContent);
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('the login screen', () => {
  it.each(['/', '/popups', '/visitors'])(
    'appears at %s without a session',
    async path => {
      serve({});

      open(path);

      await screen.findByRole('button', {name: 'Log in with a passkey'});
    },
  );

  it('appears when the session ends before the page loads its data', async () => {
    serve({'/api/operator': Response.json(operator)});

    open('/popups');

    await screen.findByRole('button', {name: 'Log in with a passkey'});
  });

  it('shows why the login failed, and lets the operator try again', async () => {
    serve({'/login/options': new Response('It failed.', {status: 500})});
    open('/popups');
    const button = await screen.findByRole<HTMLButtonElement>('button', {
      name: 'Log in with a passkey',
    });

    fireEvent.click(button);

    expect((await screen.findByRole('alert')).textContent).toBe('It failed.');
    expect(button.disabled).toBe(false);
  });
});

describe('the page for registering a passkey', () => {
  it('appears without a session', async () => {
    serve({});

    open('/register');

    await screen.findByRole('button', {name: 'Register a passkey'});
  });
});

describe('the menu', () => {
  it('lets the operator add a passkey and log out', async () => {
    await openList([]);

    fireEvent.click(screen.getByRole('button', {name: 'Hanako Tanaka'}));

    const items = screen.getAllByRole('menuitem').map(item => item.textContent);
    expect(items).toEqual(['Add a passkey', 'Log out']);
  });

  it('marks the page that is open', async () => {
    await openList([]);

    const link = screen.getByRole('link', {current: 'page'});
    expect(link.textContent).toBe('Popups');
  });
});

describe('the list of popups', () => {
  it('opens from the first page', async () => {
    serve({
      '/api/operator': Response.json(operator),
      '/api/popups': Response.json([]),
    });

    open('/');

    await screen.findByRole('heading', {name: 'Popups'});
  });

  it('says that no popups are registered', async () => {
    expect(await openList([])).toEqual(['No popups are registered.']);
  });

  it('shows a popup on the website', async () => {
    expect(await openList([webPopup])).toEqual([
      'Year-end sale now onRegistered at 2026-12-19 10:00',
      'Website: /items/Prefix match',
      '2026-12-20 00:00 –2026-12-31 23:59Shown only once',
      'Medium',
      'Every user',
      'None',
      'Results',
    ]);
  });

  it('shows the screens of apps', async () => {
    const cells = await openList([
      {
        ...webPopup,
        path: '',
        ios_screen: 'HomeViewController',
        android_screen: 'HomeActivity',
      },
    ]);

    expect(cells[1]).toBe(
      'iOS app: HomeViewControllerAndroid app: HomeActivity',
    );
  });

  it('shows the size of the control group', async () => {
    const cells = await openList([{...webPopup, holdout_percent: 20}]);

    expect(cells[5]).toBe('20%');
  });

  it.each([
    [1, 'Shown again every 1 day'],
    [7, 'Shown again every 7 days'],
  ])(
    'shows a popup that is shown again after %d days',
    async (days, expected) => {
      const cells = await openList([{...webPopup, redisplay_days: days}]);

      expect(cells[2]).toBe(`2026-12-20 00:00 –2026-12-31 23:59${expected}`);
    },
  );

  it('shows the error when loading fails', async () => {
    serve({
      '/api/operator': Response.json(operator),
      '/api/popups': new Response('listing popups failed', {status: 500}),
    });

    open('/popups');

    expect((await screen.findByRole('alert')).textContent).toBe(
      'listing popups failed',
    );
  });
});

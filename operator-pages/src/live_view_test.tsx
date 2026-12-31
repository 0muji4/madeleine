import {act, cleanup, screen} from '@testing-library/react';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import type {Live} from './api.js';
import {open, serve} from './fake_server.js';

const live: Live = {
  at: '10:30:00',
  active_users: 5,
  users_per_minute: [
    {minute: '10:01', users: 4},
    {minute: '10:02', users: 0},
    {minute: '10:03', users: 1},
  ],
  pages: [
    {name: '/', count: 3},
    {name: '/cart', count: 1},
  ],
  events: [{name: 'page_view', count: 1200}],
  popups: [
    {
      id: '1',
      headline: 'Year-end sale now on',
      displays: 3,
      clicks: 1,
      closes: 2,
    },
  ],
};

const empty: Live = {
  ...live,
  active_users: 0,
  users_per_minute: [
    {minute: '10:01', users: 0},
    {minute: '10:02', users: 0},
  ],
  pages: [],
  events: [],
  popups: [],
};

function serveLive(response: Response) {
  return serve({
    '/api/operator': Response.json({name: 'Hanako Tanaka'}),
    '/api/live': response,
  });
}

/** Opens the live view and returns its element. */
async function openLive(numbers: Live): Promise<HTMLElement> {
  serveLive(Response.json(numbers));
  open('/live');
  return screen.findByRole('main');
}

/** Makes the page wait for the next update. */
const waitForUpdate = () => act(() => vi.advanceTimersByTimeAsync(5000));

const cells = () => screen.getAllByRole('cell').map(cell => cell.textContent);

beforeEach(() => {
  vi.useFakeTimers({shouldAdvanceTime: true});
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe('the live view', () => {
  it('shows the numbers', async () => {
    const page = await openLive(live);

    expect(page.textContent).toContain('As of 10:30:00.');
    expect(page.textContent).toContain('5users in the past 30 minutes');
    expect(cells()).toEqual([
      ...['/', '3', '/cart', '1'],
      ...['page_view', '1,200'],
      ...['Year-end sale now on', '3', '1', '2'],
    ]);
  });

  it('draws a bar for each minute', async () => {
    await openLive(live);

    const bars = ['10:01: 4 users', '10:02: 0 users', '10:03: 1 user'].map(
      label =>
        (screen.getByLabelText(label).firstElementChild as HTMLElement).style
          .height,
    );
    expect(bars).toEqual(['100%', '0%', '25%']);
  });

  it('says that nothing happened', async () => {
    await openLive(empty);

    expect(cells()).toEqual([
      'No users are on a page.',
      'No events occurred.',
      'No popups were displayed, clicked or closed.',
    ]);
  });

  it('updates the numbers every 5 seconds', async () => {
    const page = await openLive(live);
    serveLive(Response.json({...live, at: '10:30:05', active_users: 1}));

    await waitForUpdate();

    expect(page.textContent).toContain('As of 10:30:05.');
    expect(page.textContent).toContain('1user in the past 30 minutes');

    serveLive(Response.json({...live, at: '10:30:10'}));
    await waitForUpdate();
    expect(page.textContent).toContain('As of 10:30:10.');
  });

  it('keeps the numbers and tries again when an update fails', async () => {
    const page = await openLive(live);
    serveLive(new Response('It failed.', {status: 500}));

    await waitForUpdate();

    expect(screen.getByRole('alert').textContent).toBe(
      'The last update failed: It failed.',
    );
    expect(page.textContent).toContain('As of 10:30:00.');

    serveLive(Response.json({...live, at: '10:30:10'}));
    await waitForUpdate();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(page.textContent).toContain('As of 10:30:10.');
  });

  it('shows the login screen when the session ends', async () => {
    await openLive(live);
    serve({});

    await waitForUpdate();

    screen.getByRole('button', {name: 'Log in with a passkey'});
  });

  it('stops the updates when the operator leaves the page', async () => {
    await openLive(live);
    const request = serveLive(Response.json(live));

    cleanup();
    await vi.advanceTimersByTimeAsync(5000);

    expect(request).not.toHaveBeenCalled();
  });
});

import {cleanup, fireEvent, screen} from '@testing-library/react';
import {afterEach, describe, expect, it, vi} from 'vitest';
import {open, serve} from './fake_server.js';

const operator = {name: 'Hanako Tanaka'};
const period = 'from=2026-12-07&to=2026-12-08';
const user = (visitor_id: string, user_id = '') => ({
  visitor_id,
  user_id,
  events: 1250,
  last_event_at: '2026-12-08 10:01:15',
});
const days = {from: '2026-12-07', to: '2026-12-08'};

const input = (label: RegExp) => screen.getByLabelText<HTMLInputElement>(label);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('the list of users', () => {
  it('shows the period that the delivery server chose, and then the one that the operator enters', async () => {
    serve({
      '/api/operator': Response.json(operator),
      '/api/users': Response.json({
        from: '2026-12-15',
        to: '2026-12-21',
        users: [user('v-9e11')],
        next: '',
      }),
      [`/api/users?visitor_id=&user_id=&${period}`]: Response.json({
        ...days,
        users: [user('v-7f3a', 'u/1 2'), user('v/2c 9d')],
        next: '',
      }),
    });
    open('/users');
    const cells = await screen.findAllByRole('cell');
    expect(cells.map(cell => cell.textContent)).toEqual([
      'v-9e11',
      'Not logged in',
      '2026-12-08 10:01:15',
      '1,250',
    ]);
    expect([input(/From/).value, input(/To/).value]).toEqual([
      '2026-12-15',
      '2026-12-21',
    ]);
    fireEvent.change(input(/From/), {target: {value: '2026-12-07'}});
    fireEvent.change(input(/To/), {target: {value: '2026-12-08'}});

    fireEvent.submit(input(/From/).form!);

    await screen.findByRole('link', {name: 'v-7f3a'});
    const links = ['v-7f3a', 'u/1 2', 'v/2c 9d'].map(name =>
      screen.getByRole('link', {name}).getAttribute('href'),
    );
    expect(links).toEqual([
      '/users/visitors/v-7f3a',
      '/users/u%2F1%202',
      '/users/visitors/v%2F2c%209d',
    ]);
    expect([input(/From/).value, input(/To/).value]).toEqual([
      '2026-12-07',
      '2026-12-08',
    ]);
    expect(screen.queryByRole('link', {name: 'Next page'})).toBeNull();
  });

  it('lists only the users with the entered IDs, and shows below the input that no user has one', async () => {
    const message = 'No user has this user ID.';
    const known = `visitor_id=v-7f3a&user_id=u-1001&${period}`;
    const unknown = `visitor_id=&user_id=u-1002&${period}`;
    serve({
      '/api/operator': Response.json(operator),
      '/api/users': Response.json({
        ...days,
        users: [user('v-7f3a'), user('v-9e11')],
        next: '',
      }),
      [`/api/users?${known}`]: Response.json({
        ...days,
        users: [user('v-7f3a', 'u-1001')],
        next: '',
      }),
      [`/api/users?${unknown}`]: Response.json(
        {field: 'user_id', message},
        {status: 400},
      ),
    });
    open('/users');
    await screen.findByRole('link', {name: 'v-9e11'});
    fireEvent.change(input(/Visitor ID/), {target: {value: 'v-7f3a'}});
    fireEvent.change(input(/User ID/), {target: {value: 'u-1001'}});

    fireEvent.submit(input(/User ID/).form!);

    await screen.findByRole('link', {name: 'u-1001'});
    expect(screen.queryByRole('link', {name: 'v-9e11'})).toBeNull();
    expect([input(/Visitor ID/).value, input(/User ID/).value]).toEqual([
      'v-7f3a',
      'u-1001',
    ]);
    fireEvent.change(input(/Visitor ID/), {target: {value: ''}});
    fireEvent.change(input(/User ID/), {target: {value: 'u-1002'}});

    fireEvent.submit(input(/User ID/).form!);

    await screen.findByText(message);
    expect(input(/User ID/).getAttribute('aria-invalid')).toBe('true');
    expect([input(/User ID/).value, input(/From/).value]).toEqual([
      'u-1002',
      '2026-12-07',
    ]);
  });

  it('continues on the next page', async () => {
    const next = `after=v-7f3a&${period}`;
    serve({
      '/api/operator': Response.json(operator),
      [`/api/users?${period}`]: Response.json({
        ...days,
        users: [user('v-7f3a')],
        next,
      }),
      [`/api/users?${next}`]: Response.json({
        ...days,
        users: [user('v-9e11')],
        next: '',
      }),
    });
    open(`/users?${period}`);

    fireEvent.click(await screen.findByRole('link', {name: 'Next page'}));

    await screen.findByRole('link', {name: 'v-9e11'});
    expect(input(/From/).value).toBe('2026-12-07');
  });

  it('says that no users had events', async () => {
    serve({
      '/api/operator': Response.json(operator),
      [`/api/users?${period}`]: Response.json({
        ...days,
        users: [],
        next: '',
      }),
    });

    open(`/users?${period}`);

    const cell = await screen.findByRole('cell');
    expect(cell.textContent).toBe(
      'No events in this period. Choose a longer period.',
    );
  });

  it('shows below the input why the delivery server rejects a day', async () => {
    const message = 'The last day is before the first day.';
    serve({
      '/api/operator': Response.json(operator),
      [`/api/users?${period}`]: Response.json(
        {field: 'to', message},
        {status: 400},
      ),
    });

    open(`/users?${period}`);

    await screen.findByText(message);
    expect(input(/To/).getAttribute('aria-invalid')).toBe('true');
    expect(input(/From/).getAttribute('aria-invalid')).toBe('false');
  });
});

describe('the events of a user', () => {
  it('shows the events in pages', async () => {
    const event = {
      id: '1',
      visitor_id: 'v-7f3a',
      user_id: 'u/1 2',
      name: 'add_to_cart',
      url: '/items/123',
      params: '{"item_id": "123"}',
      occurred_at: '2026-12-07 10:01:15',
      received_at: '2026-12-07 10:04:30',
    };
    serve({
      '/api/operator': Response.json(operator),
      '/api/users/u%2F1%202': Response.json({
        events: [event],
        next: 'before_id=1',
      }),
      '/api/users/u%2F1%202?before_id=1': Response.json({
        events: [{...event, id: '2', name: 'purchase'}],
        next: '',
      }),
    });

    open('/users/u%2F1%202');

    await screen.findByRole('heading', {name: 'User ID: u/1 2'});
    const cells = screen.getAllByRole('cell').map(cell => cell.textContent);
    expect(cells).toEqual([
      '2026-12-07 10:01:15',
      'add_to_cart',
      '/items/123',
      '{"item_id": "123"}',
      'v-7f3a',
      '2026-12-07 10:04:30',
    ]);

    fireEvent.click(screen.getByRole('link', {name: 'Next page'}));
    await screen.findByRole('cell', {name: 'purchase'});
    expect(screen.queryByRole('link', {name: 'Next page'})).toBeNull();
  });

  it('shows who used the browser at each event of a visitor', async () => {
    const event = {
      visitor_id: 'v-7f3a',
      name: 'page_view',
      url: '/',
      params: '{}',
      occurred_at: '2026-12-07 10:01:15',
      received_at: '2026-12-07 10:01:16',
    };
    serve({
      '/api/operator': Response.json(operator),
      '/api/users/visitors/v-7f3a': Response.json({
        events: [
          {...event, id: '1', user_id: 'u-1001'},
          {...event, id: '2', user_id: ''},
        ],
        next: '',
      }),
    });

    open('/users/visitors/v-7f3a');

    await screen.findByRole('heading', {name: 'Visitor ID: v-7f3a'});
    expect(
      screen.getByRole('link', {name: 'u-1001'}).getAttribute('href'),
    ).toBe('/users/u-1001');
    screen.getByRole('cell', {name: 'Not logged in'});
  });
});

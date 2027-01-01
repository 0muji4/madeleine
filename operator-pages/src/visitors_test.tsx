import {cleanup, fireEvent, screen} from '@testing-library/react';
import {afterEach, describe, expect, it, vi} from 'vitest';
import {open, serve} from './fake_server.js';

const operator = {name: 'Hanako Tanaka'};
const period = 'from=2026-12-07&to=2026-12-08';
const visitor = (id: string) => ({
  id,
  events: 1250,
  last_event_at: '2026-12-08 10:01:15',
});
const days = {from: '2026-12-07', to: '2026-12-08'};

const input = (label: RegExp) => screen.getByLabelText<HTMLInputElement>(label);

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('the list of visitors', () => {
  it('shows the period that the delivery server chose, and then the one that the operator enters', async () => {
    serve({
      '/api/operator': Response.json(operator),
      '/api/visitors': Response.json({
        from: '2026-12-15',
        to: '2026-12-21',
        visitors: [visitor('v-9e11')],
        next: '',
      }),
      [`/api/visitors?${period}`]: Response.json({
        ...days,
        visitors: [visitor('v-7f3a'), visitor('v/2c 9d')],
        next: '',
      }),
    });
    open('/visitors');
    const cells = await screen.findAllByRole('cell');
    expect(cells.map(cell => cell.textContent)).toEqual([
      'v-9e11',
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
    const links = ['v-7f3a', 'v/2c 9d'].map(name =>
      screen.getByRole('link', {name}).getAttribute('href'),
    );
    expect(links).toEqual(['/visitors/v-7f3a', '/visitors/v%2F2c%209d']);
    expect([input(/From/).value, input(/To/).value]).toEqual([
      '2026-12-07',
      '2026-12-08',
    ]);
    expect(screen.queryByRole('link', {name: 'Next page'})).toBeNull();
  });

  it('continues on the next page', async () => {
    const next = `after=v-7f3a&${period}`;
    serve({
      '/api/operator': Response.json(operator),
      [`/api/visitors?${period}`]: Response.json({
        ...days,
        visitors: [visitor('v-7f3a')],
        next,
      }),
      [`/api/visitors?${next}`]: Response.json({
        ...days,
        visitors: [visitor('v-9e11')],
        next: '',
      }),
    });
    open(`/visitors?${period}`);

    fireEvent.click(await screen.findByRole('link', {name: 'Next page'}));

    await screen.findByRole('link', {name: 'v-9e11'});
    expect(input(/From/).value).toBe('2026-12-07');
  });

  it('says that no visitors had events', async () => {
    serve({
      '/api/operator': Response.json(operator),
      [`/api/visitors?${period}`]: Response.json({
        ...days,
        visitors: [],
        next: '',
      }),
    });

    open(`/visitors?${period}`);

    const cell = await screen.findByRole('cell');
    expect(cell.textContent).toBe('No visitors had events in this period.');
  });

  it('shows below the input why the delivery server rejects a day', async () => {
    const message = 'The last day is before the first day.';
    serve({
      '/api/operator': Response.json(operator),
      [`/api/visitors?${period}`]: Response.json(
        {field: 'to', message},
        {status: 400},
      ),
    });

    open(`/visitors?${period}`);

    await screen.findByText(message);
    expect(input(/To/).getAttribute('aria-invalid')).toBe('true');
    expect(input(/From/).getAttribute('aria-invalid')).toBe('false');
  });
});

describe('the events of a visitor', () => {
  it('shows the events in pages', async () => {
    const event = {
      id: '1',
      name: 'add_to_cart',
      url: '/items/123',
      params: '{"item_id": "123"}',
      occurred_at: '2026-12-07 10:01:15',
      received_at: '2026-12-07 10:04:30',
    };
    serve({
      '/api/operator': Response.json(operator),
      '/api/visitors/v%2F2c%209d': Response.json({
        events: [event],
        next: 'after_id=1',
      }),
      '/api/visitors/v%2F2c%209d?after_id=1': Response.json({
        events: [{...event, id: '2', name: 'purchase'}],
        next: '',
      }),
    });

    open('/visitors/v%2F2c%209d');

    await screen.findByRole('heading', {name: 'v/2c 9d'});
    const cells = screen.getAllByRole('cell').map(cell => cell.textContent);
    expect(cells).toEqual([
      '2026-12-07 10:01:15',
      'add_to_cart',
      '/items/123',
      '{"item_id": "123"}',
      '2026-12-07 10:04:30',
    ]);

    fireEvent.click(screen.getByRole('link', {name: 'Next page'}));
    await screen.findByRole('cell', {name: 'purchase'});
    expect(screen.queryByRole('link', {name: 'Next page'})).toBeNull();
  });
});

import {cleanup, screen} from '@testing-library/react';
import {afterEach, describe, expect, it, vi} from 'vitest';
import type {PopupResults} from './api.js';
import {open, serve} from './fake_server.js';

const results: PopupResults = {
  headline: 'Year-end sale now on',
  conversion_event_name: 'purchase',
  conversion_window_days: 7,
  groups: [
    {name: 'Treatment group', users: 4000, converted: 480, rate: '12.0%'},
    {name: 'Control group', users: 4000, converted: 400, rate: '10.0%'},
  ],
  difference: '+2.0 points',
  treatment_share: '',
  control_share: '',
  verdict: '',
  verdict_at: '2027-01-05 00:00',
};

/** Opens the results page and returns its element. */
async function openResults(response: Response): Promise<HTMLElement> {
  serve({
    '/api/operator': Response.json({name: 'Hanako Tanaka'}),
    '/api/popups/1/results': response,
  });
  open('/popups/1/results');
  return screen.findByRole('main');
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('the results page', () => {
  it('compares the groups', async () => {
    const page = await openResults(Response.json(results));

    const rows = screen
      .getAllByRole('row')
      .map(row => [...row.children].map(cell => cell.textContent));
    expect(rows).toEqual([
      [
        'Group',
        'Users who matched the delivery conditions',
        'Users who converted',
        'Conversion rate',
      ],
      ['Treatment group', '4,000', '480', '12.0%'],
      ['Control group', '4,000', '400', '10.0%'],
    ]);
    expect(page.textContent).toContain(
      'Conversion event: purchase within 7 days after matching',
    );
    expect(page.textContent).toContain('Difference: +2.0 points.');
    expect(page.textContent).toContain(
      'The verdict appears at 2027-01-05 00:00,',
    );
  });

  it('shows the verdict', async () => {
    const page = await openResults(
      Response.json({
        ...results,
        verdict: 'Raised the conversion rate',
        verdict_at: '',
      }),
    );

    expect(page.textContent).toContain('Verdict: Raised the conversion rate.');
    expect(page.textContent).not.toContain('The verdict appears at');
  });

  it('warns when the sizes of the groups drifted apart', async () => {
    await openResults(
      Response.json({
        ...results,
        treatment_share: '60.0%',
        control_share: '40.0%',
      }),
    );

    expect(screen.getByRole('alert').textContent).toContain(
      'The treatment group has 60.0% of the users and the control group 40.0%,',
    );
  });

  it('counts only the users of a popup without a conversion event', async () => {
    await openResults(
      Response.json({
        ...results,
        conversion_event_name: '',
        conversion_window_days: 0,
        difference: '',
        verdict_at: '',
      }),
    );

    const cells = screen.getAllByRole('cell').map(cell => cell.textContent);
    expect(cells).toEqual([
      'Treatment group',
      '4,000',
      'Control group',
      '4,000',
    ]);
    const link = screen.getByRole('link', {name: 'edit page'});
    expect(link.getAttribute('href')).toBe('/popups/1');
  });

  it('shows below the menu why the results cannot be computed', async () => {
    await openResults(new Response('It failed.', {status: 500}));

    expect(screen.getByRole('alert').textContent).toBe('It failed.');
    screen.getByRole('link', {name: 'Popups'});
  });
});

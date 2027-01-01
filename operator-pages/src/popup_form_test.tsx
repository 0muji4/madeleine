import {
  cleanup,
  fireEvent,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import type {Condition, Popup, PopupFormData} from './api.js';
import {open, serve} from './fake_server.js';

const empty: Popup = {
  headline: '',
  body: '',
  image_hash: '',
  image_url: '',
  button_label: '',
  button_url: '',
  button_color: '',
  path: '',
  path_match: 'exact',
  ios_screen: '',
  android_screen: '',
  starts_at: '',
  ends_at: '',
  shows_again: false,
  redisplay_days: '',
  priority: 'Medium',
  audience: {shared: [], groups: []},
  compares: false,
  treatment_percent: '',
  conversion_event_name: '',
  conversion_window_days: '',
};

const registered: Popup = {
  ...empty,
  headline: 'Year-end sale now on',
  body: '10% off everything.\nUntil December 31.',
  button_label: 'Shop the sale',
  button_url: '/sale',
  path: '/items/',
  path_match: 'prefix',
  starts_at: '2026-12-20T00:00',
  ends_at: '2026-12-31T23:59',
};

const condition: Condition = {
  item: 'country',
  comparison: 'in',
  event_name: '',
  path: '',
  path_match: 'exact',
  times: '',
  past_days: '',
  parameters: [],
  property_name: '',
  value: '',
  includes_no_value: false,
};

const form = (popup: Popup): PopupFormData => ({
  popup,
  comparison_locked: false,
  conversion_locked: false,
  period_locked: false,
  property_names: ['plan', 'points'],
  countries_unavailable: false,
});

const hash = '0a'.repeat(32);

/** Opens the page for registering a popup, or for changing the popup of data, on a delivery server with responses besides the usual ones. */
async function openForm(
  data?: PopupFormData,
  responses: Record<string, Response> = {},
) {
  const request = serve({
    '/api/operator': Response.json({name: 'Hanako Tanaka'}),
    '/api/popups': Response.json([]),
    '/api/popups/new': Response.json(form(empty)),
    '/api/popups/1': Response.json(data ?? null),
    'POST /api/popups': new Response(null, {status: 204}),
    'PUT /api/popups/1': new Response(null, {status: 204}),
    'POST /api/images': Response.json({hash}),
    'POST /api/audience-sentence': Response.json({sentence: 'Every user'}),
    ...responses,
  });
  open(data ? '/popups/1' : '/popups/new');
  await screen.findByRole('heading', {level: 1});
  return request;
}

const invalid = (field: string, message: string) =>
  Response.json({field, message}, {status: 400});

function enter(input: HTMLElement, value: string) {
  fireEvent.change(input, {target: {value}});
}

function choose(select: HTMLElement, option: string) {
  fireEvent.mouseDown(select);
  fireEvent.click(screen.getByRole('option', {name: option}));
}

function addCondition(place: HTMLElement, item: string) {
  fireEvent.click(within(place).getByRole('button', {name: 'Add a condition'}));
  fireEvent.click(screen.getByRole('menuitem', {name: item}));
}

function chooseImage(file: File) {
  const input = document.querySelector<HTMLInputElement>('input[type=file]')!;
  fireEvent.change(input, {target: {files: [file]}});
}

/** Saves the popup, waits for the list of popups, and returns the popup that request received. */
async function save(request: ReturnType<typeof serve>): Promise<Popup> {
  fireEvent.submit(document.querySelector('form')!);
  await screen.findByRole('heading', {name: 'Popups'});
  const [, init] = request.mock.calls.findLast(
    ([path, init]) => path.startsWith('/api/popups') && init,
  )!;
  return JSON.parse(init!.body as string);
}

/** The messages that the page sent to the preview. */
let sent: Record<string, string>[];

beforeEach(() => {
  sent = [];
  const preview = {
    postMessage(content: Record<string, string>) {
      sent.push(content);
    },
  };
  vi.spyOn(HTMLIFrameElement.prototype, 'contentWindow', 'get').mockReturnValue(
    preview as unknown as WindowProxy,
  );
  let files = 0;
  vi.spyOn(URL, 'createObjectURL').mockImplementation(
    () => `blob:image-${++files}`,
  );
  vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('the page for registering a popup', () => {
  it('registers the entered values and opens the list', async () => {
    const request = await openForm();

    enter(screen.getByLabelText(/^Headline/), 'Year-end sale now on');
    enter(
      screen.getByLabelText('Body'),
      '10% off everything.\nUntil December 31.',
    );
    enter(screen.getByLabelText(/^Button label/), 'Shop the sale');
    enter(screen.getByLabelText(/^Button URL/), '/sale');
    enter(screen.getByLabelText('Website: target page path'), '/items/');
    choose(screen.getByLabelText('Match'), 'Prefix match');
    enter(screen.getByLabelText(/^Delivery period start/), '2026-12-20T00:00');
    enter(screen.getByLabelText(/^Delivery period end/), '2026-12-31T23:59');

    expect(await save(request)).toEqual(registered);
    expect(request).toHaveBeenCalledWith(
      '/api/popups',
      expect.objectContaining({method: 'POST'}),
    );
  });

  it('asks for the days only when the popup is shown again', async () => {
    const request = await openForm();
    expect(screen.queryByLabelText(/^Days after the last display/)).toBeNull();

    fireEvent.click(screen.getByLabelText('Show again'));
    enter(screen.getByLabelText(/^Days after the last display/), '7');

    expect(await save(request)).toMatchObject({
      shows_again: true,
      redisplay_days: '7',
    });
  });

  it('shows the reason at the rejected value and keeps the entered values', async () => {
    await openForm(undefined, {
      'POST /api/popups': invalid('button_url', 'Enter a button URL.'),
    });
    enter(screen.getByLabelText(/^Headline/), 'Sale');

    fireEvent.submit(document.querySelector('form')!);

    await screen.findByText('Enter a button URL.');
    const input = screen.getByLabelText(/^Button URL/);
    expect(input.getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(input);
    expect(screen.getByLabelText<HTMLInputElement>(/^Headline/).value).toBe(
      'Sale',
    );
  });

  it('keeps the entered values when the session has ended', async () => {
    await openForm(undefined, {
      'POST /api/popups': new Response('', {status: 401}),
    });
    enter(screen.getByLabelText(/^Headline/), 'Sale');

    fireEvent.submit(document.querySelector('form')!);

    expect((await screen.findByRole('alert')).textContent).toBe(
      'Your session has ended. Log in in another tab, and try again.',
    );
    expect(screen.getByLabelText<HTMLInputElement>(/^Headline/).value).toBe(
      'Sale',
    );
  });
});

describe('the page for changing a popup', () => {
  it('sends the registered values with the changed one', async () => {
    const request = await openForm(form(registered));

    enter(screen.getByLabelText(/^Headline/), 'Last day of the sale');

    expect(await save(request)).toEqual({
      ...registered,
      headline: 'Last day of the sale',
    });
    expect(request).toHaveBeenCalledWith(
      '/api/popups/1',
      expect.objectContaining({method: 'PUT'}),
    );
  });

  it.each([
    {lock: 'period_locked', labels: ['starts_at', 'ends_at']},
    {lock: 'comparison_locked', labels: ['treatment_percent']},
    {
      lock: 'conversion_locked',
      labels: ['conversion_event_name', 'conversion_window_days'],
    },
  ])('makes the inputs of $lock read-only', async ({lock, labels}) => {
    const popup = {...registered, compares: true, treatment_percent: '10'};
    await openForm({...form(popup), [lock]: true});

    const readOnly = document.querySelectorAll('input[readonly]');
    expect([...readOnly].map(input => input.id)).toEqual(labels);
  });
});

describe('the comparison', () => {
  it('asks for the percentage only when the effect is compared', async () => {
    const request = await openForm();
    expect(screen.queryByLabelText(/^Treatment group/)).toBeNull();

    fireEvent.click(screen.getByLabelText('Compare the effect'));
    enter(screen.getByLabelText(/^Treatment group/), '10');

    expect(await save(request)).toMatchObject({
      compares: true,
      treatment_percent: '10',
    });
  });

  it.each([
    {percent: '10', want: 'The other 80% do not take part in the comparison'},
    {percent: '50', want: 'Every user takes part in the comparison'},
    {percent: '51', want: 'a control group of the same size'},
  ])('explains the groups at $percent%', async ({percent, want}) => {
    await openForm(
      form({...registered, compares: true, treatment_percent: percent}),
    );

    screen.getByText(want, {exact: false});
  });

  it('cannot be chosen or left after the delivery starts', async () => {
    await openForm({...form(registered), comparison_locked: true});

    const choices = within(
      screen.getByRole('radiogroup', {name: 'Comparing the effect'}),
    ).getAllByRole<HTMLInputElement>('radio');
    expect(choices.map(choice => choice.disabled)).toEqual([true, true]);
  });

  it('shows above the form an error on the percentage without its input', async () => {
    await openForm(form(registered), {
      'PUT /api/popups/1': invalid(
        'treatment_percent',
        'The delivery started.',
      ),
    });

    fireEvent.submit(document.querySelector('form')!);

    expect((await screen.findByRole('alert')).textContent).toBe(
      'The delivery started.',
    );
  });
});

describe('the image', () => {
  const file = new File(['1'], 'sale.png');

  it('is uploaded when the operator saves the popup', async () => {
    const request = await openForm();

    chooseImage(file);

    expect(request).not.toHaveBeenCalledWith('/api/images', expect.anything());
    expect((await save(request)).image_hash).toBe(hash);
    expect(request).toHaveBeenCalledWith('/api/images', {
      method: 'POST',
      body: file,
    });
  });

  it('shows why the delivery server rejects the file', async () => {
    await openForm(undefined, {
      'POST /api/images': invalid('image', 'The image is too large.'),
    });
    chooseImage(file);

    fireEvent.submit(document.querySelector('form')!);

    await screen.findByText('The image is too large.');
    screen.getByText('sale.png');
  });

  it('can be removed', async () => {
    const request = await openForm(form({...registered, image_hash: hash}));

    fireEvent.click(screen.getByRole('button', {name: 'Remove the image'}));

    expect((await save(request)).image_hash).toBe('');
  });

  it('is either a file or a URL', async () => {
    await openForm();
    const button = screen.getByRole<HTMLButtonElement>('button', {
      name: 'Choose an image',
    });
    const url = screen.getByLabelText<HTMLInputElement>('Or image URL');

    enter(url, 'https://cdn.example.com/sale.png');
    expect(button.disabled).toBe(true);
    enter(url, '');
    chooseImage(file);
    expect(url.disabled).toBe(true);
  });
});

describe('the button color', () => {
  it('is the one that the operator chooses', async () => {
    const request = await openForm();

    enter(screen.getByLabelText('Button color'), '#1f3a93');

    expect(sent.at(-1)).toMatchObject({buttonColor: '#1f3a93'});
    expect((await save(request)).button_color).toBe('#1f3a93');
  });

  it('returns to the one of the template', async () => {
    const request = await openForm(
      form({...registered, button_color: '#1f3a93'}),
    );

    fireEvent.click(
      screen.getByRole('button', {name: 'Use the color of the template'}),
    );

    expect((await save(request)).button_color).toBe('');
  });
});

describe('the preview', () => {
  it('receives the registered values, and each change', async () => {
    await openForm(form({...registered, button_url: ' /sale '}));
    const content = {
      headline: 'Year-end sale now on',
      body: '10% off everything.\nUntil December 31.',
      imageUrl: '',
      buttonLabel: 'Shop the sale',
      buttonUrl: '/sale',
      buttonColor: '',
    };
    expect(sent.at(-1)).toEqual(content);

    enter(screen.getByLabelText(/^Headline/), 'Last day');

    expect(sent.at(-1)).toEqual({...content, headline: 'Last day'});
  });

  it('is not drawn again for the values that it does not show', async () => {
    await openForm(form(registered));
    const before = sent.length;

    enter(screen.getByLabelText('Website: target page path'), '/');

    expect(sent.length).toBe(before);
  });

  it.each([
    {
      name: 'the uploaded image',
      popup: {image_hash: hash},
      want: `/madeleine/images/${hash}`,
    },
    {
      name: 'the image of the URL',
      popup: {image_url: ' https://cdn.example.com/sale.png '},
      want: 'https://cdn.example.com/sale.png',
    },
    {
      name: 'no image for a URL that the delivery server rejects',
      popup: {image_url: 'http://cdn.example.com/sale.png'},
      want: '',
    },
  ])('shows $name', async ({popup, want}) => {
    await openForm(form({...registered, ...popup}));

    expect(sent.at(-1)!.imageUrl).toBe(want);
  });

  it('shows the chosen file until the operator chooses another', async () => {
    await openForm(form({...registered, image_hash: hash}));

    chooseImage(new File(['1'], 'first.png'));
    enter(screen.getByLabelText(/^Headline/), 'Sale');
    expect(sent.at(-1)!.imageUrl).toBe('blob:image-1');
    chooseImage(new File(['2'], 'second.png'));

    expect(sent.at(-1)!.imageUrl).toBe('blob:image-2');
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:image-1');
  });
});

describe('the audience', () => {
  it('accepts a count of 0 only for "At most"', async () => {
    await openForm();
    addCondition(
      screen.getByRole('group', {name: 'Shared conditions'}),
      'Number of events',
    );
    const row = within(screen.getByRole('group', {name: 'Number of events'}));
    expect(row.getByLabelText('Times').getAttribute('min')).toBe('1');

    choose(row.getByLabelText('Comparison'), 'At most');

    expect(row.getByLabelText('Times').getAttribute('min')).toBe('0');
  });

  it('has conditions on behavior with event parameters', async () => {
    const request = await openForm();
    fireEvent.click(screen.getByRole('button', {name: 'Add an “or” group'}));
    const group = screen.getByRole('group', {name: '“Or” group 1'});

    addCondition(group, 'Number of events');
    const row = within(screen.getByRole('group', {name: 'Number of events'}));
    enter(row.getByLabelText('Event name'), 'add_to_cart');
    enter(row.getByLabelText('Times'), '2');
    enter(row.getByLabelText('In the past days'), '7');
    fireEvent.click(row.getByRole('button', {name: 'Add an event parameter'}));
    enter(row.getByLabelText('Event parameter'), 'gift');
    choose(row.getAllByLabelText('Comparison')[1], 'Is true or false');

    expect((await save(request)).audience).toEqual({
      shared: [],
      groups: [
        [
          {
            ...condition,
            item: 'behavior',
            comparison: 'at_least',
            event_name: 'add_to_cart',
            times: '2',
            past_days: '7',
            parameters: [
              {
                name: 'gift',
                comparison: 'is',
                value: 'true',
                includes_no_value: false,
              },
            ],
          },
        ],
      ],
    });
  });

  it('has conditions on user properties', async () => {
    const request = await openForm();

    addCondition(
      screen.getByRole('group', {name: 'Shared conditions'}),
      'User property',
    );
    choose(screen.getByLabelText('Property'), 'plan');
    enter(screen.getByLabelText('Values, separated by commas'), 'free, trial');
    fireEvent.click(screen.getByLabelText('No value'));

    expect((await save(request)).audience.shared).toEqual([
      {
        ...condition,
        item: 'user_property',
        property_name: 'plan',
        value: 'free, trial',
        includes_no_value: true,
      },
    ]);
  });

  it.each([
    {comparison: 'Is none of', value: 'JP', kept: true},
    {comparison: 'At least', value: '', kept: false},
  ])(
    'has the value "$value" after changing to "$comparison"',
    async ({comparison, value, kept}) => {
      const property = {
        ...condition,
        item: 'user_property',
        property_name: 'plan',
        value: 'JP',
        includes_no_value: true,
      };
      const audience = {shared: [property], groups: []};
      const request = await openForm(form({...registered, audience}));

      choose(screen.getByLabelText('Comparison'), comparison);

      expect((await save(request)).audience.shared[0]).toMatchObject({
        value,
        includes_no_value: kept,
      });
    },
  );

  it('loses a removed condition', async () => {
    const language = {...condition, item: 'language', value: 'ja'};
    const country = {...condition, value: 'JP'};
    const audience = {shared: [language, country], groups: []};
    const request = await openForm(form({...registered, audience}));

    fireEvent.click(
      screen.getByRole('button', {name: 'Remove the condition on Language'}),
    );

    expect((await save(request)).audience.shared).toEqual([country]);
  });

  it('is described in a sentence', async () => {
    const audience = {shared: [{...condition, value: 'JP'}], groups: []};
    const request = await openForm(form({...registered, audience}), {
      'POST /api/audience-sentence': Response.json({
        sentence: 'Users whose country is JP',
      }),
    });

    await waitFor(() =>
      expect(screen.getByRole('status').textContent).toBe(
        'Users whose country is JP',
      ),
    );
    expect(request).toHaveBeenCalledWith('/api/audience-sentence', {
      method: 'POST',
      body: JSON.stringify(audience),
    });
  });

  it('shows what an incomplete condition lacks', async () => {
    const audience = {shared: [], groups: [[condition, condition]]};
    await openForm(form({...registered, audience}), {
      'POST /api/audience-sentence': invalid('groups.0.1', 'Enter the values.'),
    });

    const reason = await screen.findByText('Enter the values.');

    const rows = screen.getAllByRole('group', {name: 'Country'});
    expect(rows.map(row => row.contains(reason))).toEqual([false, true]);
    expect(reason.classList.contains('Mui-error')).toBe(false);
  });

  it('warns that no user has a country without a database of countries', async () => {
    const audience = {shared: [condition], groups: []};
    await openForm({
      ...form({...registered, audience}),
      countries_unavailable: true,
    });

    expect(screen.getByRole('alert').textContent).toMatch(
      /^The delivery server has no database of countries/,
    );
  });
});

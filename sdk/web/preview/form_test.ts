import {
  type MockInstance,
  afterEach,
  beforeEach,
  describe,
  expect,
  it,
  vi,
} from 'vitest';

describe('the script of the form', () => {
  const hash = '0a'.repeat(32);
  /** The messages that the script sent to each preview. */
  let sent: MockInstance<Window['postMessage']>[];

  /** Shows a form with the given values, and runs the script on it. */
  async function openForm(values: Record<string, string>): Promise<void> {
    document.body.innerHTML = `<form id="popup">
      <input name="headline"><textarea name="body"></textarea>
      <input type="file" name="image"><input name="image_url">
      <input type="hidden" name="image_hash"><input type="checkbox" name="remove_image">
      <input name="button_label"><input name="button_url">
      <iframe></iframe><iframe></iframe></form>`;
    for (const [name, value] of Object.entries(values)) {
      input(name).value = value;
    }
    sent = [...document.querySelectorAll('iframe')].map(preview =>
      vi
        .spyOn(preview.contentWindow!, 'postMessage')
        .mockImplementation(() => {}),
    );
    vi.resetModules();
    await import('./form.js');
  }

  function input(name: string): HTMLInputElement {
    return document.querySelector<HTMLInputElement>(`[name=${name}]`)!;
  }

  /** Lets the marketer change the input name. */
  function change(name: string, properties: Partial<HTMLInputElement>): void {
    for (const [key, value] of Object.entries(properties)) {
      Object.defineProperty(input(name), key, {value, configurable: true});
    }
    input(name).dispatchEvent(new Event('input', {bubbles: true}));
  }

  beforeEach(() => {
    let files = 0;
    vi.spyOn(URL, 'createObjectURL').mockImplementation(
      () => `blob:image-${++files}`,
    );
    vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('sends the values of the opened form to both previews', async () => {
    await openForm({
      headline: ' Year-end sale now on ',
      body: '10% off everything.\nUntil December 31.',
      image_hash: hash,
      button_label: 'Shop the sale',
      button_url: ' /sale ',
    });
    const want = {
      headline: 'Year-end sale now on',
      body: '10% off everything.\nUntil December 31.',
      imageUrl: `/madeleine/images/${hash}`,
      buttonLabel: 'Shop the sale',
      buttonUrl: '/sale',
    };

    window.dispatchEvent(new Event('pageshow'));

    for (const postMessage of sent) {
      expect(postMessage.mock.calls).toEqual([[want, location.origin]]);
    }
  });

  it('sends the values again when one changes', async () => {
    await openForm({headline: 'Sale'});

    change('headline', {value: 'Sale now'});

    expect(sent[0]).toHaveBeenLastCalledWith(
      expect.objectContaining({headline: 'Sale now'}),
      location.origin,
    );
  });

  it.each<{name: string; values: Record<string, string>; want: string}>([
    {
      name: 'prefers the image URL to the registered image',
      values: {
        image_hash: hash,
        image_url: 'https://cdn.example.com/sale.png',
      },
      want: 'https://cdn.example.com/sale.png',
    },
    {
      name: 'sends no image URL that the delivery server rejects',
      values: {image_url: 'http://cdn.example.com/sale.png'},
      want: '',
    },
    {name: 'sends no image when none is entered', values: {}, want: ''},
  ])('$name', async ({values, want}) => {
    await openForm(values);

    change('headline', {value: 'Sale'});

    expect(sent[0].mock.lastCall![0].imageUrl).toBe(want);
  });

  it('sends no image after the marketer removes the registered one', async () => {
    await openForm({image_hash: hash});

    change('remove_image', {checked: true});

    expect(sent[0].mock.lastCall![0].imageUrl).toBe('');
  });

  it('keeps one URL for a chosen file until another is chosen', async () => {
    const first = new File(['1'], 'first.png');
    const second = new File(['2'], 'second.png');
    await openForm({image_hash: hash});

    change('image', {files: [first] as unknown as FileList});
    change('headline', {value: 'Sale'});
    change('image', {files: [second] as unknown as FileList});
    change('image', {files: [] as unknown as FileList});

    expect(sent[0].mock.calls.map(([content]) => content.imageUrl)).toEqual([
      'blob:image-1',
      'blob:image-1',
      'blob:image-2',
      `/madeleine/images/${hash}`,
    ]);
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:image-1');
    expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:image-2');
  });
});

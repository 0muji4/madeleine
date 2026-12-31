import {cleanup, fireEvent, screen} from '@testing-library/react';
import {afterEach, describe, expect, it, vi} from 'vitest';
import type {ImportResult} from './api.js';
import {open, serve} from './fake_server.js';

const imported: ImportResult = {
  message: '',
  imported: 1200,
  rejected: 0,
  rows: [],
};

const file = new File(['user_id,rank\nu-1,gold\n'], 'ranks.csv');

/** Imports file on a delivery server that returns response, and returns the texts of the messages about the result. */
async function importFile(response: Response) {
  const request = serve({
    '/api/operator': Response.json({name: 'Hanako Tanaka'}),
    'POST /api/user-properties': response,
  });
  open('/user-properties');
  await screen.findByRole('button', {name: 'Choose a CSV file'});
  fireEvent.change(document.querySelector('input[type=file]')!, {
    target: {files: [file]},
  });
  screen.getByText('ranks.csv');
  fireEvent.click(screen.getByRole('button', {name: 'Import'}));
  const alerts = await screen.findAllByRole('alert');
  return {request, messages: alerts.map(alert => alert.textContent)};
}

const importButton = () =>
  screen.getByRole<HTMLButtonElement>('button', {name: 'Import'});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('the page for importing user properties', () => {
  it('imports the file', async () => {
    const {request, messages} = await importFile(Response.json(imported));

    expect(request).toHaveBeenCalledWith('/api/user-properties', {
      method: 'POST',
      body: file,
    });
    expect(messages).toEqual(['1,200 rows were imported.']);
  });

  it('needs a file for each import', async () => {
    await importFile(Response.json(imported));

    expect(importButton().disabled).toBe(true);
    expect(screen.queryByText('ranks.csv')).toBeNull();
  });

  it('lists the rows that were not imported', async () => {
    const {messages} = await importFile(
      Response.json({
        ...imported,
        imported: 1,
        rejected: 3,
        rows: [
          {line: 3, reason: 'the user ID is empty'},
          {line: 5, reason: 'the user ID is empty'},
        ],
      }),
    );

    expect(messages).toEqual([
      '1 row was imported.',
      '3 rows were not imported. Correct the file and upload it again. The table shows the first 2.',
    ]);
    const cells = screen.getAllByRole('cell').map(cell => cell.textContent);
    expect(cells).toEqual([
      '3',
      'the user ID is empty',
      '5',
      'the user ID is empty',
    ]);
  });

  it('shows why the import stopped and how many rows it imported', async () => {
    const {messages} = await importFile(
      Response.json(
        {...imported, message: 'The import stopped.', imported: 10000},
        {status: 500},
      ),
    );

    expect(messages).toEqual([
      'The import stopped.',
      '10,000 rows were imported.',
    ]);
  });

  it('says that the session has ended', async () => {
    const {messages} = await importFile(new Response('', {status: 401}));

    expect(messages).toEqual([
      'Your session has ended. Log in in another tab, and try again.',
    ]);
  });
});

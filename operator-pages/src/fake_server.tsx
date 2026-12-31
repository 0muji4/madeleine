import {render} from '@testing-library/react';
import {createMemoryRouter} from 'react-router';
import {RouterProvider} from 'react-router/dom';
import {vi} from 'vitest';
import {routes} from './routes.js';

/** Makes the delivery server return the response for each request, such as "/api/popups" and "POST /api/popups", and 401 for the others. */
export function serve(responses: Record<string, Response>) {
  const request = vi.fn(async (path: string, init?: RequestInit) => {
    const key = init?.method ? `${init.method} ${path}` : path;
    return responses[key]?.clone() ?? new Response('', {status: 401});
  });
  vi.stubGlobal('fetch', request);
  return request;
}

/** Opens the page at path. */
export function open(path: string) {
  render(
    <RouterProvider
      router={createMemoryRouter(routes, {initialEntries: [path]})}
    />,
  );
}

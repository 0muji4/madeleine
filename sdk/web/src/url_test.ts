import {describe, expect, it} from 'vitest';

import {recordedURL} from './url.js';

describe('recordedURL', () => {
  it.each([
    {
      name: 'removes parameters not in queryParams',
      url: '/items?id=123&t=secret',
      queryParams: ['id'],
      want: '/items?id=123',
    },
    {
      name: 'removes the whole query when queryParams is empty',
      url: '/items?id=123&t=secret',
      queryParams: [],
      want: '/items',
    },
    {
      name: 'keeps parameters in their original order',
      url: '/search?q=shoes&utm_source=mail&page=2',
      queryParams: ['page', 'q'],
      want: '/search?q=shoes&page=2',
    },
    {
      name: 'keeps every value of a repeated parameter',
      url: '/search?tag=sale&tag=new',
      queryParams: ['tag'],
      want: '/search?tag=sale&tag=new',
    },
  ])('$name', ({url, queryParams, want}) => {
    expect(recordedURL(new URL(url, 'https://example.com'), queryParams)).toBe(
      want,
    );
  });
});

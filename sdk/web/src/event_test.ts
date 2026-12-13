import {create} from '@bufbuild/protobuf';
import {afterEach, describe, expect, it, vi} from 'vitest';

import {createEvent} from './event';
import {ValueSchema, type Value} from './gen/madeleine/v1/collect_pb';

describe('createEvent', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it.each<[string, string | number | boolean, Value['kind']]>([
    ['string', '123', {case: 'stringValue', value: '123'}],
    ['integer', 2980, {case: 'intValue', value: 2980n}],
    ['non-integer number', 0.1, {case: 'doubleValue', value: 0.1}],
    [
      'integer above the safe range',
      2 ** 53,
      {case: 'doubleValue', value: 2 ** 53},
    ],
    ['boolean', true, {case: 'boolValue', value: true}],
  ])('converts a %s parameter', (_, param, want) => {
    const event = createEvent('add_to_cart', {param}, '/items/123');

    expect(event.params.param).toEqual(create(ValueSchema, {kind: want}));
  });

  it('records the occurrence time with the browser clock', () => {
    vi.useFakeTimers({now: 1797160695000});

    const event = createEvent('add_to_cart', {}, '/items/123');

    expect(event.occurredAtMs).toBe(1797160695000n);
  });

  it('assigns a different UUIDv4 to each event', () => {
    const uuidv4 =
      /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;

    const a = createEvent('add_to_cart', {}, '/items/123');
    const b = createEvent('add_to_cart', {}, '/items/123');

    expect(a.eventId).toMatch(uuidv4);
    expect(b.eventId).toMatch(uuidv4);
    expect(a.eventId).not.toBe(b.eventId);
  });
});

import {create} from '@bufbuild/protobuf';

import {
  EventSchema,
  ValueSchema,
  type Event,
  type Value,
} from './gen/madeleine/v1/collect_pb.js';

/** Event parameters that the website's code passes with a custom event. */
export type Params = Record<string, string | number | boolean>;

/** Creates an event with an event ID and the occurrence time measured by the browser's clock. */
export function createEvent(name: string, params: Params, url: string): Event {
  return create(EventSchema, {
    eventId: crypto.randomUUID(),
    name,
    params: Object.fromEntries(
      Object.entries(params).map(([key, value]) => [key, toValue(value)]),
    ),
    url,
    occurredAtMs: BigInt(Date.now()),
  });
}

function toValue(value: string | number | boolean): Value {
  switch (typeof value) {
    case 'string':
      return create(ValueSchema, {kind: {case: 'stringValue', value}});
    case 'boolean':
      return create(ValueSchema, {kind: {case: 'boolValue', value}});
    default:
      return Number.isSafeInteger(value)
        ? create(ValueSchema, {kind: {case: 'intValue', value: BigInt(value)}})
        : create(ValueSchema, {kind: {case: 'doubleValue', value}});
  }
}

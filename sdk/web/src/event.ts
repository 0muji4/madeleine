import {create} from '@bufbuild/protobuf';

import {
  EventSchema,
  ValueSchema,
  type Event,
  type Value,
} from './gen/madeleine/v1/collect_pb';

/** Web サイトのコードが、カスタムイベントとともに渡すイベントパラメータ。 */
export type Params = Record<string, string | number | boolean>;

/** イベントID と、ブラウザの時計で測った発生日時を付けたイベントを作る。 */
export function createEvent(name: string, params: Params, url: string): Event {
  return create(EventSchema, {
    eventId: uuidv4(),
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

// crypto.randomUUID は HTTPS のページでしか使えないので、HTTP のページでも使える
// crypto.getRandomValues から UUIDv4 を作る。
function uuidv4(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
  return [
    hex.slice(0, 8),
    hex.slice(8, 12),
    hex.slice(12, 16),
    hex.slice(16, 20),
    hex.slice(20),
  ].join('-');
}

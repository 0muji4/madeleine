import {create, equals, fromBinary, toBinary} from '@bufbuild/protobuf';
import {readFileSync, writeFileSync} from 'node:fs';
import {dirname, join} from 'node:path';
import {fileURLToPath} from 'node:url';
import {describe, expect, it} from 'vitest';

import {CollectRequestSchema} from './gen/madeleine/v1/collect_pb.js';

const testdata = (name: string) =>
  join(
    dirname(fileURLToPath(import.meta.url)),
    '../../../proto/testdata',
    name,
  );

// The message that the Go and TypeScript tests share. Keep it equal to want in proto/format_test.go.
const want = create(CollectRequestSchema, {
  sentAtMs: 1797160920000n,
  events: [
    {
      eventId: '7c9e6679-7425-40de-944b-e07fc1f90ae7',
      name: 'add_to_cart',
      params: {
        item_id: {kind: {case: 'stringValue', value: '123'}},
        price: {kind: {case: 'intValue', value: 2980n}},
        discount: {kind: {case: 'doubleValue', value: 0.1}},
        gift: {kind: {case: 'boolValue', value: true}},
      },
      url: '/items/123',
      occurredAtMs: 1797160695000n,
    },
  ],
});

describe('CollectRequest', () => {
  // UPDATE_FIXTURES=1 npm test writes want serialized by TypeScript.
  if (process.env.UPDATE_FIXTURES) {
    writeFileSync(
      testdata('collect_request_ts.binpb'),
      toBinary(CollectRequestSchema, want),
    );
  }

  // Protocol Buffers does not define the order in which map entries are serialized,
  // so compare the deserialized results instead of the bytes.
  for (const name of ['collect_request_go.binpb', 'collect_request_ts.binpb']) {
    it(`decodes ${name}`, () => {
      const got = fromBinary(
        CollectRequestSchema,
        readFileSync(testdata(name)),
      );
      expect(equals(CollectRequestSchema, got, want)).toBe(true);
    });
  }
});

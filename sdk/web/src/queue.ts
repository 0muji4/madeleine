import {create, fromBinary, toBinary} from '@bufbuild/protobuf';

import {
  CollectRequestSchema,
  CollectResponseSchema,
  EventSchema,
  UserPropertySchema,
  type CollectResponse,
  type Event,
  type UserProperty,
} from './gen/madeleine/v1/collect_pb.js';
import {
  loadEvents,
  loadLastSentAtMs,
  loadUserProperties,
  saveEvents,
  saveLastSentAtMs,
  saveUserProperties,
} from './storage.js';

const path = '/madeleine/v1/events';
const batchDelayMs = 1000;
// Browsers limit the total body size of in-flight keepalive requests to 64KiB.
const keepaliveBytes = 64 * 1024;
// The maximum size in bytes of the sent_at_ms field (1 byte of tag and at most 10 bytes of varint).
const sentAtBytes = 11;
// The delivery server discards events more than 11 minutes old, so the SDK does not send events older than 10 minutes.
const maxEventAgeMs = 10 * 60 * 1000;
// The delivery server limits the number of requests per minute for each visitor ID, so space out the requests from one tab.
const minSendIntervalMs = 500;
const firstRetryDelayMs = 1000;
const maxRetryDelayMs = 60 * 1000;

/** Holds the events and the user properties not yet sent and sends them to the delivery server in batches. */
export class EventQueue {
  private readonly events: Event[] = loadEvents() ?? [];
  private readonly properties: UserProperty[] = loadUserProperties() ?? [];
  private readonly sending = new Set<string>();
  private readonly sendingProperties = new Set<UserProperty>();
  private sendingBytes = 0;
  private responded = false;
  private failures = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private lastSentAtMs = loadLastSentAtMs();

  /** onResponse receives the CollectResponse of each request whose events the delivery server accepted. */
  constructor(
    private readonly onResponse: (response: CollectResponse) => void = () => {},
  ) {}

  /** Holds an event and sends it together with the events that occur within 1 second. */
  add(event: Event): void {
    this.events.push(event);
    saveEvents(this.events);
    this.scheduleFlush();
  }

  /**
   * Holds an event and sends it at the end of the current task together with the other held events.
   * If 0.5 seconds have not passed since the previous send, it sends them when 0.5 seconds have passed.
   */
  addWithoutWaiting(event: Event): void {
    this.events.push(event);
    saveEvents(this.events);
    // Keep the retry interval, so that the browser does not send a request for each event while the delivery server is down.
    if (this.failures > 0) {
      this.scheduleFlush();
      return;
    }
    queueMicrotask(() => this.flushAfterInterval());
  }

  /**
   * Holds a user property and sends it in the same way as an event added without waiting.
   * It replaces a property of the same name not yet being sent, whose value the delivery server would overwrite.
   */
  setUserProperty(property: UserProperty): void {
    const kept = this.properties.filter(
      p => p.name !== property.name || this.sendingProperties.has(p),
    );
    this.properties.splice(0, this.properties.length, ...kept, property);
    saveUserProperties(this.properties);
    if (this.failures > 0) {
      this.scheduleFlush();
      return;
    }
    queueMicrotask(() => this.flushAfterInterval());
  }

  /**
   * Reloads the events from sessionStorage.
   * A page restored from the bfcache still holds in memory the events from when it was left, even after the next page updated sessionStorage.
   */
  reload(): void {
    const saved = loadEvents();
    // When sessionStorage is unavailable, the unsent events exist only in memory, so keep the events in memory.
    if (saved !== undefined) {
      this.events.splice(0, this.events.length, ...saved);
    }
    const savedProperties = loadUserProperties();
    if (savedProperties !== undefined) {
      this.properties.splice(0, this.properties.length, ...savedProperties);
    }
  }

  /**
   * Sends at once, without waiting for the send interval, the user properties not being sent and as many events not being sent as fit within the keepalive limit.
   * Until the first response returns, it sends one request at a time.
   * It deletes without sending the events older than 10 minutes and the events that exceed the limit by themselves.
   */
  flush(): void {
    clearTimeout(this.timer);
    this.timer = undefined;
    // The delivery server issues a visitor ID to a request without a visitor ID in its cookie.
    // If the next request is sent before the first response returns, it is issued a different visitor ID too.
    if (
      !this.responded &&
      (this.sending.size > 0 || this.sendingProperties.size > 0)
    ) {
      return;
    }

    const batch: Event[] = [];
    const dropped: Event[] = [];
    const oldest = Date.now() - maxEventAgeMs;
    const properties = this.properties.filter(
      p => !this.sendingProperties.has(p),
    );
    const baseBytes =
      sentAtBytes +
      languageFieldBytes(navigator.language) +
      properties.reduce((sum, p) => sum + userPropertyFieldBytes(p), 0);
    let bodyBytes = baseBytes;
    for (const event of this.events) {
      if (this.sending.has(event.eventId)) {
        continue;
      }
      if (Number(event.occurredAtMs) < oldest) {
        dropped.push(event);
        continue;
      }
      const bytes = eventFieldBytes(event);
      // An event that exceeds the limit by itself can never be sent.
      if (baseBytes + bytes > keepaliveBytes) {
        dropped.push(event);
        continue;
      }
      if (this.sendingBytes + bodyBytes + bytes > keepaliveBytes) {
        break;
      }
      batch.push(event);
      bodyBytes += bytes;
    }
    this.remove(dropped);
    if (batch.length > 0 || properties.length > 0) {
      void this.send(batch, properties);
    }
  }

  private scheduleFlush(): void {
    this.timer ??= setTimeout(() => this.flushAfterInterval(), batchDelayMs);
  }

  /** Sends at once if 0.5 seconds have passed since the previous send, or when 0.5 seconds have passed otherwise. */
  private flushAfterInterval(): void {
    // Even if the clock goes back, wait no longer than 0.5 seconds.
    const waitMs = Math.min(
      this.lastSentAtMs + minSendIntervalMs - Date.now(),
      minSendIntervalMs,
    );
    if (waitMs <= 0) {
      this.flush();
      return;
    }
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.flush(), waitMs);
  }

  private async send(
    batch: Event[],
    properties: UserProperty[],
  ): Promise<void> {
    const body = toBinary(
      CollectRequestSchema,
      create(CollectRequestSchema, {
        sentAtMs: BigInt(Date.now()),
        events: batch,
        userProperties: properties,
        // The delivery server matches the language that the user prefers most with the languages of popups.
        language: navigator.language,
      }),
    );
    for (const event of batch) {
      this.sending.add(event.eventId);
    }
    for (const property of properties) {
      this.sendingProperties.add(property);
    }
    this.sendingBytes += body.length;
    this.lastSentAtMs = Date.now();
    saveLastSentAtMs(this.lastSentAtMs);

    let response: Response | undefined;
    try {
      response = await fetch(path, {
        method: 'POST',
        headers: {'Content-Type': 'application/protobuf'},
        body,
        keepalive: true,
      });
      this.responded = true;
    } catch {
      // If no response returned, it is unknown whether the request reached the delivery server, so retry.
    }

    for (const event of batch) {
      this.sending.delete(event.eventId);
    }
    for (const property of properties) {
      this.sendingProperties.delete(property);
    }
    this.sendingBytes -= body.length;
    if (response === undefined || isRetryable(response.status)) {
      this.scheduleRetry(response);
      return;
    }
    // Events that got a 2xx response were recorded. Events that got any other status would not be accepted on retry either.
    this.failures = 0;
    this.remove(batch);
    this.removeProperties(properties);
    // Send the events and the user properties that waited for the first response, and the events that did not fit within the limit.
    if (
      this.events.some(event => !this.sending.has(event.eventId)) ||
      this.properties.some(p => !this.sendingProperties.has(p))
    ) {
      this.flushAfterInterval();
    }
    if (response.ok) {
      await this.read(response);
    }
  }

  /** Reads the body of a 2xx response as a CollectResponse and passes it to onResponse. */
  private async read(response: Response): Promise<void> {
    let collected: CollectResponse;
    try {
      collected = fromBinary(
        CollectResponseSchema,
        new Uint8Array(await response.arrayBuffer()),
      );
    } catch {
      // A 2xx response was returned, so the events were recorded.
      return;
    }
    this.onResponse(collected);
  }

  /** Retries the held events at intervals that grow as failures continue. */
  private scheduleRetry(response: Response | undefined): void {
    this.failures++;
    // Make the interval a random number from 0 to the cap (full jitter), so that the retries of browsers that failed while the delivery server was down do not concentrate at the same time.
    const backoffMs =
      Math.random() *
      Math.min(maxRetryDelayMs, firstRetryDelayMs * 2 ** (this.failures - 1));
    clearTimeout(this.timer);
    this.timer = setTimeout(
      () => this.flushAfterInterval(),
      Math.max(backoffMs, retryAfterMs(response)),
    );
  }

  private removeProperties(properties: readonly UserProperty[]): void {
    if (properties.length === 0) {
      return;
    }
    const kept = this.properties.filter(p => !properties.includes(p));
    this.properties.splice(0, this.properties.length, ...kept);
    saveUserProperties(this.properties);
  }

  private remove(events: readonly Event[]): void {
    if (events.length === 0) {
      return;
    }
    const ids = new Set(events.map(event => event.eventId));
    const kept = this.events.filter(event => !ids.has(event.eventId));
    this.events.splice(0, this.events.length, ...kept);
    saveEvents(this.events);
  }
}

/** Reports whether the status code means that the request was temporarily not accepted. */
function isRetryable(status: number): boolean {
  return status === 408 || status === 429 || status >= 500;
}

/** Returns the seconds of the Retry-After header in milliseconds, or 0 if the header is missing or not in seconds. */
function retryAfterMs(response: Response | undefined): number {
  const seconds = Number(response?.headers.get('Retry-After') ?? 0);
  return Number.isFinite(seconds) && seconds > 0 ? seconds * 1000 : 0;
}

/** The number of bytes that adding one event to a CollectRequest adds. */
function eventFieldBytes(event: Event): number {
  const length = toBinary(EventSchema, event).length;
  return 1 + varintBytes(length) + length;
}

/** The number of bytes that adding one user property to a CollectRequest adds. */
function userPropertyFieldBytes(property: UserProperty): number {
  const length = toBinary(UserPropertySchema, property).length;
  return 1 + varintBytes(length) + length;
}

/** The number of bytes of the language field of a CollectRequest. An empty string is not serialized. */
function languageFieldBytes(language: string): number {
  const length = new TextEncoder().encode(language).length;
  return length === 0 ? 0 : 1 + varintBytes(length) + length;
}

function varintBytes(value: number): number {
  let bytes = 1;
  for (let rest = value >>> 7; rest > 0; rest >>>= 7) {
    bytes++;
  }
  return bytes;
}

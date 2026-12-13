import {create, toBinary} from '@bufbuild/protobuf';

import {
  CollectRequestSchema,
  EventSchema,
  type Event,
} from './gen/madeleine/v1/collect_pb';
import {loadEvents, saveEvents} from './storage';

const path = '/madeleine/v1/events';
const batchDelayMs = 1000;
// keepalive を指定したリクエストは、送信中のボディの合計が 64KiB までに制限される。
const keepaliveBytes = 64 * 1024;
// sent_at_ms のフィールドの最大の大きさ。タグが 1 バイト、varint が最大 10 バイトである。
const sentAtBytes = 11;

/** 送っていないイベントを保持し、まとめて配信サーバーに送る。 */
export class EventQueue {
  private readonly events: Event[] = loadEvents();
  private readonly sending = new Set<string>();
  private sendingBytes = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;

  /** イベントを保持し、1 秒以内に発生したイベントとまとめて送る。 */
  add(event: Event): void {
    this.events.push(event);
    saveEvents(this.events);
    this.scheduleFlush();
  }

  /**
   * 送信中でないイベントを、keepalive の上限に収まるだけすぐに送る。
   * 1 件だけで上限を超えるイベントは、送らずに削除する。
   */
  flush(): void {
    clearTimeout(this.timer);
    this.timer = undefined;

    const batch: Event[] = [];
    const tooLarge: Event[] = [];
    let bodyBytes = sentAtBytes;
    for (const event of this.events) {
      if (this.sending.has(event.eventId)) {
        continue;
      }
      const bytes = eventFieldBytes(event);
      if (sentAtBytes + bytes > keepaliveBytes) {
        tooLarge.push(event);
        continue;
      }
      if (this.sendingBytes + bodyBytes + bytes > keepaliveBytes) {
        break;
      }
      batch.push(event);
      bodyBytes += bytes;
    }
    // 1 件だけで上限を超えるイベントは、いつまでも送れないので、保持し続けない。
    this.remove(tooLarge);
    if (batch.length > 0) {
      this.send(batch);
    }
  }

  private scheduleFlush(): void {
    this.timer ??= setTimeout(() => this.flush(), batchDelayMs);
  }

  private send(batch: Event[]): void {
    const body = toBinary(
      CollectRequestSchema,
      create(CollectRequestSchema, {
        sentAtMs: BigInt(Date.now()),
        events: batch,
      }),
    );
    for (const event of batch) {
      this.sending.add(event.eventId);
    }
    this.sendingBytes += body.length;

    fetch(path, {
      method: 'POST',
      headers: {'Content-Type': 'application/protobuf'},
      body,
      keepalive: true,
    })
      .then(response => {
        if (!response.ok) {
          return;
        }
        this.remove(batch);
        // 上限に収まらずに残ったイベントを送る。
        if (this.events.some(event => !this.sending.has(event.eventId))) {
          this.scheduleFlush();
        }
      })
      .catch(() => {
        // 応答がなかったイベントは保持し続け、次の送信で送る。
      })
      .finally(() => {
        for (const event of batch) {
          this.sending.delete(event.eventId);
        }
        this.sendingBytes -= body.length;
      });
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

/** CollectRequest の events フィールドに 1 件のイベントを入れたときの大きさ。 */
function eventFieldBytes(event: Event): number {
  const length = toBinary(EventSchema, event).length;
  return 1 + varintBytes(length) + length;
}

function varintBytes(value: number): number {
  let bytes = 1;
  for (let rest = value >>> 7; rest > 0; rest >>>= 7) {
    bytes++;
  }
  return bytes;
}

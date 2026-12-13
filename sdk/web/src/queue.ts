import {create, toBinary} from '@bufbuild/protobuf';

import {
  CollectRequestSchema,
  EventSchema,
  type Event,
} from './gen/madeleine/v1/collect_pb';
import {loadEvents, saveEvents} from './storage';

const path = '/madeleine/v1/events';
const batchDelayMs = 1000;
// ブラウザは keepalive を指定した送信中のリクエストのボディの合計を 64KiB までに制限する。
const keepaliveBytes = 64 * 1024;
// sent_at_ms のフィールドの最大のバイト数（タグの 1 バイトと varint の最大 10 バイト）。
const sentAtBytes = 11;

/** 送っていないイベントを保持し、まとめて配信サーバーに送る。 */
export class EventQueue {
  private readonly events: Event[] = loadEvents();
  private readonly sending = new Set<string>();
  private sendingBytes = 0;
  private responded = false;
  private timer: ReturnType<typeof setTimeout> | undefined;

  /** イベントを保持し、1 秒以内に発生したイベントとまとめて送る。 */
  add(event: Event): void {
    this.events.push(event);
    saveEvents(this.events);
    this.scheduleFlush();
  }

  /**
   * 送信中でないイベントを keepalive の上限に収まるだけすぐに送る。
   * 最初のレスポンスが返るまではリクエストを 1 件ずつ送る。
   * 1 件だけで上限を超えるイベントは送らずに削除する。
   */
  flush(): void {
    clearTimeout(this.timer);
    this.timer = undefined;
    // 配信サーバーは、Cookie にビジター ID がないリクエストにビジター ID を発行する。
    // 最初のレスポンスが返る前に次のリクエストを送ると、そのリクエストにも別のビジター ID が発行される。
    if (!this.responded && this.sending.size > 0) {
      return;
    }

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
    // 1 件だけで上限を超えるイベントはいつまでも送れないので削除する。
    this.remove(tooLarge);
    if (batch.length > 0) {
      void this.send(batch);
    }
  }

  private scheduleFlush(): void {
    this.timer ??= setTimeout(() => this.flush(), batchDelayMs);
  }

  private async send(batch: Event[]): Promise<void> {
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

    let ok = false;
    try {
      const response = await fetch(path, {
        method: 'POST',
        headers: {'Content-Type': 'application/protobuf'},
        body,
        keepalive: true,
      });
      this.responded = true;
      ok = response.ok;
    } catch {
      // レスポンスが返らなかったときはイベントを保持し続け、次の送信で送る。
    }

    for (const event of batch) {
      this.sending.delete(event.eventId);
    }
    this.sendingBytes -= body.length;
    if (!ok) {
      return;
    }
    this.remove(batch);
    // 最初のレスポンスを待っていたイベントと上限に収まらずに残ったイベントを送る。
    if (this.events.some(event => !this.sending.has(event.eventId))) {
      this.flush();
    }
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

/** CollectRequest に 1 件のイベントを加えたときに増えるバイト数。 */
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

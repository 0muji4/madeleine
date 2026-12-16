import {create, fromBinary, toBinary} from '@bufbuild/protobuf';

import {
  CollectRequestSchema,
  CollectResponseSchema,
  EventSchema,
  type CollectResponse,
  type Event,
} from './gen/madeleine/v1/collect_pb.js';
import {
  loadEvents,
  loadLastSentAtMs,
  saveEvents,
  saveLastSentAtMs,
} from './storage.js';

const path = '/madeleine/v1/events';
const batchDelayMs = 1000;
// ブラウザは keepalive を指定した送信中のリクエストのボディの合計を 64KiB までに制限する。
const keepaliveBytes = 64 * 1024;
// sent_at_ms のフィールドの最大のバイト数（タグの 1 バイトと varint の最大 10 バイト）。
const sentAtBytes = 11;
// 配信サーバーは発生から 11 分より前のイベントを破棄するので、SDK は 10 分を過ぎたイベントを送らない。
const maxEventAgeMs = 10 * 60 * 1000;
// 配信サーバーはビジター ID ごとに 1 分間のリクエストの数に上限を設けるので、1 つのタブから送る間隔を空ける。
const minSendIntervalMs = 500;
const firstRetryDelayMs = 1000;
const maxRetryDelayMs = 60 * 1000;

/** 送っていないイベントを保持し、まとめて配信サーバーに送る。 */
export class EventQueue {
  private readonly events: Event[] = loadEvents() ?? [];
  private readonly sending = new Set<string>();
  private sendingBytes = 0;
  private responded = false;
  private failures = 0;
  private timer: ReturnType<typeof setTimeout> | undefined;
  private lastSentAtMs = loadLastSentAtMs();

  /** onResponse は、配信サーバーがイベントを受け付けたリクエストごとに、レスポンスの CollectResponse を受け取る。 */
  constructor(
    private readonly onResponse: (response: CollectResponse) => void = () => {},
  ) {}

  /** イベントを保持し、1 秒以内に発生したイベントとまとめて送る。 */
  add(event: Event): void {
    this.events.push(event);
    saveEvents(this.events);
    this.scheduleFlush();
  }

  /**
   * イベントを保持し、発生したタスクの終わりに、保持しているほかのイベントとまとめて送る。
   * 前の送信から 0.5 秒たっていなければ、0.5 秒たった時点で送る。
   */
  addWithoutWaiting(event: Event): void {
    this.events.push(event);
    saveEvents(this.events);
    // 配信サーバーが止まっている間に、ブラウザがイベントのたびにリクエストを送らないように、再送の間隔を守る。
    if (this.failures > 0) {
      this.scheduleFlush();
      return;
    }
    queueMicrotask(() => this.flushAfterInterval());
  }

  /**
   * sessionStorage からイベントを読み込み直す。
   * bfcache から復元されたページは、移った先のページが sessionStorage を更新したあとも、離れたときのイベントをメモリに持っている。
   */
  reload(): void {
    const saved = loadEvents();
    // sessionStorage を使えないときは、送っていないイベントがメモリにしかないので、メモリのイベントを残す。
    if (saved !== undefined) {
      this.events.splice(0, this.events.length, ...saved);
    }
  }

  /**
   * 送信中でないイベントを keepalive の上限に収まるだけ、送信の間隔を待たずにすぐに送る。
   * 最初のレスポンスが返るまではリクエストを 1 件ずつ送る。
   * 発生から 10 分を過ぎたイベントと 1 件だけで上限を超えるイベントは、送らずに削除する。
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
    const dropped: Event[] = [];
    const oldest = Date.now() - maxEventAgeMs;
    let bodyBytes = sentAtBytes;
    for (const event of this.events) {
      if (this.sending.has(event.eventId)) {
        continue;
      }
      if (Number(event.occurredAtMs) < oldest) {
        dropped.push(event);
        continue;
      }
      const bytes = eventFieldBytes(event);
      // 1 件だけで上限を超えるイベントはいつまでも送れない。
      if (sentAtBytes + bytes > keepaliveBytes) {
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
    if (batch.length > 0) {
      void this.send(batch);
    }
  }

  private scheduleFlush(): void {
    this.timer ??= setTimeout(() => this.flushAfterInterval(), batchDelayMs);
  }

  /** 前の送信から 0.5 秒たっていればすぐに送り、たっていなければ 0.5 秒たった時点で送る。 */
  private flushAfterInterval(): void {
    // 時計が戻っても、0.5 秒より長くは待たない。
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
      // レスポンスが返らなかったときは、配信サーバーに届いたかが分からないので再送する。
    }

    for (const event of batch) {
      this.sending.delete(event.eventId);
    }
    this.sendingBytes -= body.length;
    if (response === undefined || isRetryable(response.status)) {
      this.scheduleRetry(response);
      return;
    }
    // 2xx が返ったイベントは記録された。それ以外のステータスコードが返ったイベントは再送しても受け付けられない。
    this.failures = 0;
    this.remove(batch);
    // 最初のレスポンスを待っていたイベントと上限に収まらずに残ったイベントを送る。
    if (this.events.some(event => !this.sending.has(event.eventId))) {
      this.flushAfterInterval();
    }
    if (response.ok) {
      await this.read(response);
    }
  }

  /** 2xx のレスポンスの本文を CollectResponse として読み、onResponse に渡す。 */
  private async read(response: Response): Promise<void> {
    let collected: CollectResponse;
    try {
      collected = fromBinary(
        CollectResponseSchema,
        new Uint8Array(await response.arrayBuffer()),
      );
    } catch {
      // 2xx が返ったので、イベントは記録された。
      return;
    }
    this.onResponse(collected);
  }

  /** 失敗が続くほど間隔を広げて、保持しているイベントを再送する。 */
  private scheduleRetry(response: Response | undefined): void {
    this.failures++;
    // 配信サーバーの停止中に送信に失敗したブラウザの再送が同じ時刻に集中しないように、間隔を 0 から上限までの乱数にする（フルジッター）。
    const backoffMs =
      Math.random() *
      Math.min(maxRetryDelayMs, firstRetryDelayMs * 2 ** (this.failures - 1));
    clearTimeout(this.timer);
    this.timer = setTimeout(
      () => this.flushAfterInterval(),
      Math.max(backoffMs, retryAfterMs(response)),
    );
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

/** 一時的に受け付けられなかったことを示すステータスコードかどうか。 */
function isRetryable(status: number): boolean {
  return status === 408 || status === 429 || status >= 500;
}

/** Retry-After ヘッダーの秒数をミリ秒で返す。ヘッダーがないか秒数でなければ 0 を返す。 */
function retryAfterMs(response: Response | undefined): number {
  const seconds = Number(response?.headers.get('Retry-After') ?? 0);
  return Number.isFinite(seconds) && seconds > 0 ? seconds * 1000 : 0;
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

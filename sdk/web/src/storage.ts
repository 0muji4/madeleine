import {fromJson, toJson, type JsonValue} from '@bufbuild/protobuf';

import {EventSchema, type Event} from './gen/madeleine/v1/collect_pb';

const key = 'madeleine_events';

/** 前のページまでに保存したイベントを sessionStorage から読み込む。読み込めなければ、空の配列を返す。 */
export function loadEvents(): Event[] {
  try {
    const saved = sessionStorage.getItem(key);
    if (saved === null) {
      return [];
    }
    return (JSON.parse(saved) as JsonValue[]).map(event =>
      fromJson(EventSchema, event),
    );
  } catch {
    // sessionStorage を使えないときと、保存した値を読めないときは、前のページまでのイベントを読み込まずに始める。
    return [];
  }
}

/** イベントを sessionStorage に保存する。保存できなくても、例外を投げない。 */
export function saveEvents(events: readonly Event[]): void {
  try {
    sessionStorage.setItem(
      key,
      JSON.stringify(events.map(event => toJson(EventSchema, event))),
    );
  } catch {
    // sessionStorage を使えないときと、容量を超えたときは、イベントをメモリだけに保持する。
  }
}

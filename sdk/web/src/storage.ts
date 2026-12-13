import {fromJson, toJson, type JsonValue} from '@bufbuild/protobuf';

import {EventSchema, type Event} from './gen/madeleine/v1/collect_pb';

const key = 'madeleine_events';

/**
 * 保存したイベントを sessionStorage から読み込む。
 * sessionStorage を使えなければ undefined を返し、保存した値を読めなければ空の配列を返す。
 */
export function loadEvents(): Event[] | undefined {
  let saved: string | null;
  try {
    saved = sessionStorage.getItem(key);
  } catch {
    return undefined;
  }
  if (saved === null) {
    return [];
  }
  try {
    return (JSON.parse(saved) as JsonValue[]).map(event =>
      fromJson(EventSchema, event),
    );
  } catch {
    // 保存した値を読めないときは、保存したイベントを読み込まずに始める。
    return [];
  }
}

/** イベントを sessionStorage に保存する。保存できなくても例外を投げない。 */
export function saveEvents(events: readonly Event[]): void {
  try {
    sessionStorage.setItem(
      key,
      JSON.stringify(events.map(event => toJson(EventSchema, event))),
    );
  } catch {
    // sessionStorage を使えないときと容量を超えたときは、イベントをメモリだけに保持する。
  }
}

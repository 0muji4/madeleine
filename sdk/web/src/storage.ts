import {fromJson, toJson, type JsonValue} from '@bufbuild/protobuf';

import {EventSchema, type Event} from './gen/madeleine/v1/collect_pb.js';

const key = 'madeleine_events';

/**
 * 保存したイベントを sessionStorage から読み込む。
 * sessionStorage を使えなければ undefined を返し、sessionStorage の文字列をイベントの配列にデシリアライズできなければ空の配列を返す。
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

const lastSentAtKey = 'madeleine_last_sent_at';

/** このタブで最後にリクエストを送った時刻（UNIX 時間のミリ秒）を sessionStorage から読み込む。読み込めなければ 0 を返す。 */
export function loadLastSentAtMs(): number {
  try {
    return Number(sessionStorage.getItem(lastSentAtKey) ?? 0) || 0;
  } catch {
    return 0;
  }
}

/** このタブで最後にリクエストを送った時刻を sessionStorage に保存する。保存できなくても例外を投げない。 */
export function saveLastSentAtMs(ms: number): void {
  try {
    sessionStorage.setItem(lastSentAtKey, String(ms));
  } catch {
    // sessionStorage を使えないときは、送った時刻をメモリだけに保持する。
  }
}

const shownPopupsKey = 'madeleine_shown_popups';

/** このタブで表示したポップアップの ID を sessionStorage から読み込む。読み込めなければ空の配列を返す。 */
export function loadShownPopupIDs(): string[] {
  try {
    return JSON.parse(
      sessionStorage.getItem(shownPopupsKey) ?? '[]',
    ) as string[];
  } catch {
    return [];
  }
}

/** このタブで表示したポップアップの ID を sessionStorage に保存する。保存できなくても例外を投げない。 */
export function saveShownPopupIDs(ids: readonly string[]): void {
  try {
    sessionStorage.setItem(shownPopupsKey, JSON.stringify(ids));
  } catch {
    // sessionStorage を使えないときは、表示したポップアップの ID をメモリだけに保持する。
  }
}

const conditionEventNamesKey = 'madeleine_condition_event_names';

/** 行動の条件に使われているイベント名を localStorage から読み込む。読み込めなければ空の配列を返す。 */
export function loadConditionEventNames(): string[] {
  try {
    return JSON.parse(
      localStorage.getItem(conditionEventNamesKey) ?? '[]',
    ) as string[];
  } catch {
    return [];
  }
}

/**
 * 行動の条件に使われているイベント名を localStorage に保存し、同じブラウザの別のタブでも使えるようにする。
 * 保存できなくても例外を投げない。
 */
export function saveConditionEventNames(names: readonly string[]): void {
  try {
    localStorage.setItem(conditionEventNamesKey, JSON.stringify(names));
  } catch {
    // localStorage を使えないときは、行動の条件に使われているイベントも 1 秒まとめて送る。
  }
}

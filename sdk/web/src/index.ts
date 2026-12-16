/**
 * @fileoverview Web サイトに組み込み、ユーザーの行動をイベントとして配信サーバーに送る SDK。
 */

import {createEvent, type Params} from './event.js';
import {observePageViews} from './pageview.js';
import {PopupScheduler} from './popup.js';
import {EventQueue} from './queue.js';
import {loadConditionEventNames, saveConditionEventNames} from './storage.js';
import {recordedURL} from './url.js';

export type {Params};

/** init に渡すオプション。 */
export interface InitOptions {
  /** URL に残して送るクエリパラメータの名前。指定しなければクエリをすべて除いて送る。 */
  queryParams?: string[];
  /** ログイン中の会員の、Web サイトが割り当てたユーザー ID。ログインしていなければ指定しない。 */
  userId?: string;
}

const popups = new PopupScheduler(addEvent);
const queue = new EventQueue(response => {
  saveConditionEventNames(response.conditionEventNames);
  popups.receive(response);
});
let queryParams: readonly string[] = [];
// ブラウザに保存すると、ログインの有効期限が切れた後のページでも残るので、ページのメモリだけに持つ。
let userId = '';

/** カスタムイベントを計測する。popup_ で始まる名前は、SDK がポップアップの操作に使うので受け付けない。 */
export function track(name: string, params: Params = {}): void {
  if (name.startsWith('popup_')) {
    console.warn(`madeleine: the event name ${name} is reserved for popups`);
    return;
  }
  addEvent(name, params);
}

/**
 * 以降のイベントに付けるユーザー ID を変える。ページを読み込み直さずにログインやログアウトをしたときに呼ぶ。
 * ログアウトしたときは、ユーザー ID を指定しない。
 */
export function setUserId(id?: string): void {
  userId = id ?? '';
}

/**
 * ページビューの計測と、タブが非表示になったときの送信を始める。
 * ページを読み込むたびに 1 回だけ呼ぶ。ログイン中のページでは、会員のユーザー ID を渡す。
 */
export function init(options: InitOptions = {}): void {
  queryParams = options.queryParams ?? [];
  setUserId(options.userId);
  observePageViews(trackPageView);
  // ページを移るときやタブを閉じるときは待つ間にページが閉じられるので、タブが非表示になった時点で、送信の間隔も待たずに送る。
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') {
      queue.flush();
    }
  });
  // ブラウザが bfcache からページを復元しても、init は呼ばれず popstate も発生しない。
  addEventListener('pageshow', event => {
    if (event.persisted) {
      queue.reload();
      trackPageView();
    }
  });
}

function trackPageView(): void {
  addEvent('page_view', {});
}

function addEvent(name: string, params: Params): void {
  const event = createEvent(name, params, recordedURL(location, queryParams));
  event.userId = userId;
  popups.eventOccurred(event);
  // 配信サーバーがポップアップを決める契機となるイベントは、表示が遅れないように、まとめて送るのを待たずに送る。
  if (name === 'page_view' || loadConditionEventNames().includes(name)) {
    queue.addWithoutWaiting(event);
  } else {
    queue.add(event);
  }
}

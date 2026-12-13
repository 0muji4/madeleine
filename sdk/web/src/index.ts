/**
 * @fileoverview Web サイトに組み込み、ユーザーの行動をイベントとして配信サーバーに送る SDK。
 */

import type {Event} from './gen/madeleine/v1/collect_pb';
import {createEvent, type Params} from './event';
import {observePageViews} from './pageview';
import {loadEvents, saveEvents} from './storage';
import {recordedURL} from './url';

export type {Params};

/** init に渡すオプション。 */
export interface InitOptions {
  /** URL に残して送るクエリパラメータの名前。指定しなければ、クエリをすべて除いて送る。 */
  queryParams?: string[];
}

const pending: Event[] = loadEvents();
let queryParams: readonly string[] = [];

/** カスタムイベントを計測する。 */
export function track(name: string, params: Params = {}): void {
  pending.push(createEvent(name, params, recordedURL(location, queryParams)));
  saveEvents(pending);
}

/** ページビューの計測を始める。ページを読み込むたびに 1 回だけ呼ぶ。 */
export function init(options: InitOptions = {}): void {
  queryParams = options.queryParams ?? [];
  observePageViews(() => track('page_view'));
}

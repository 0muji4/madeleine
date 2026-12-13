/**
 * @fileoverview Web サイトに組み込み、ユーザーの行動をイベントとして配信サーバーに送る SDK。
 */

import type {Event} from './gen/madeleine/v1/collect_pb';
import {createEvent, type Params} from './event';

export type {Params};

const pending: Event[] = [];

/** カスタムイベントを計測する。 */
export function track(name: string, params: Params = {}): void {
  pending.push(createEvent(name, params, location.pathname + location.search));
}

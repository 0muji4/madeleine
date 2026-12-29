/**
 * @fileoverview The SDK that a website embeds to send users' actions to the delivery server as events.
 */

import {create} from '@bufbuild/protobuf';

import {createEvent, type Params} from './event.js';
import {UserPropertySchema} from './gen/madeleine/v1/collect_pb.js';
import {observePageViews} from './pageview.js';
import {PopupScheduler} from './popup.js';
import {EventQueue} from './queue.js';
import {loadConditionEventNames, saveConditionEventNames} from './storage.js';
import {recordedURL} from './url.js';

export type {Params};

/** Options for init. */
export interface InitOptions {
  /** The names of the query parameters kept in the URL that is sent. If not given, all queries are removed. */
  queryParams?: string[];
  /** The user ID that the website assigned to the logged-in member. Omit it if no one is logged in. */
  userId?: string;
}

const popups = new PopupScheduler(addEvent);
const queue = new EventQueue(response => {
  saveConditionEventNames(response.conditionEventNames);
  popups.receive(response);
});
let queryParams: readonly string[] = [];
// Keep the user ID only in page memory, because in browser storage it would remain on pages after the login expires.
let userId = '';

/** Measures a custom event. Names starting with popup_ are rejected, because the SDK uses them for popup interactions. */
export function track(name: string, params: Params = {}): void {
  if (name.startsWith('popup_')) {
    console.warn(`madeleine: the event name ${name} is reserved for popups`);
    return;
  }
  addEvent(name, params);
}

/**
 * Changes the user ID attached to subsequent events. Call it when the user logs in or out without reloading the page.
 * Omit the user ID when the user logs out.
 */
export function setUserId(id?: string): void {
  userId = id ?? '';
}

/**
 * Sets a user property, an attribute of the user such as the plan, which popups can use in their delivery conditions.
 * Call it when the website learns or changes the attribute, such as when a member logs in or changes the plan.
 * Pass null to clear the value.
 *
 * @param name A name that starts with a letter and has up to 40 letters, digits and underscores.
 * @param value A string of up to 100 characters, a number or a valid Date. The delivery server ignores other names and values.
 */
export function setUserProperty(
  name: string,
  value: string | number | Date | null,
): void {
  // BigInt throws for the NaN of an invalid Date.
  if (value instanceof Date && Number.isNaN(value.getTime())) {
    return;
  }
  queue.setUserProperty(
    create(UserPropertySchema, {
      name,
      value:
        typeof value === 'string'
          ? {case: 'stringValue', value}
          : typeof value === 'number'
            ? {case: 'numberValue', value}
            : value instanceof Date
              ? {case: 'timeValueMs', value: BigInt(value.getTime())}
              : {case: undefined},
      setAtMs: BigInt(Date.now()),
    }),
  );
}

/**
 * Starts suppressing popups, such as while a payment sheet is open. While any suppression continues,
 * the SDK discards the popups that arrive and sends neither popup_impression nor popup_holdout.
 * It can be called before init, and the suppression lasts until endPopupSuppression is called with the same id or the page is reloaded.
 *
 * @param id An identifier of the suppression, such as checkout_sheet. Include the name of the component,
 *   so that another component that ends its own suppression does not end this one.
 */
export function startPopupSuppression(id: string): void {
  popups.startSuppression(id);
}

/** Ends the suppression of popups that startPopupSuppression started with id. */
export function endPopupSuppression(id: string): void {
  popups.endSuppression(id);
}

/**
 * Starts measuring page views and sending events when the tab becomes hidden.
 * Call it once each time a page loads. On pages where a member is logged in, pass the member's user ID.
 */
export function init(options: InitOptions = {}): void {
  queryParams = options.queryParams ?? [];
  setUserId(options.userId);
  observePageViews(trackPageView);
  // Moving to another page or closing the tab can close the page while it waits, so send as soon as the tab becomes hidden, without waiting for the send interval.
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') {
      queue.flush();
    }
  });
  // When the browser restores a page from the bfcache, init is not called and no popstate occurs.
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
  // Send the events that can trigger the delivery server to decide on a popup without waiting to batch them, so that the display is not delayed.
  if (name === 'page_view' || loadConditionEventNames().includes(name)) {
    queue.addWithoutWaiting(event);
  } else {
    queue.add(event);
  }
}

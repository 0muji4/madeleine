import {fromJson, toJson, type JsonValue} from '@bufbuild/protobuf';

import {EventSchema, type Event} from './gen/madeleine/v1/collect_pb.js';

const key = 'madeleine_events';

/**
 * Loads the saved events from sessionStorage.
 * Returns undefined if sessionStorage is unavailable, and an empty array if the string in sessionStorage cannot be deserialized into an array of events.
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

/** Saves events to sessionStorage. Does not throw even if it cannot save them. */
export function saveEvents(events: readonly Event[]): void {
  try {
    sessionStorage.setItem(
      key,
      JSON.stringify(events.map(event => toJson(EventSchema, event))),
    );
  } catch {
    // When sessionStorage is unavailable or full, keep the events only in memory.
  }
}

const lastSentAtKey = 'madeleine_last_sent_at';

/** Loads from sessionStorage the time (Unix time in milliseconds) when this tab last sent a request, or returns 0 if it cannot. */
export function loadLastSentAtMs(): number {
  try {
    return Number(sessionStorage.getItem(lastSentAtKey) ?? 0) || 0;
  } catch {
    return 0;
  }
}

/** Saves to sessionStorage the time when this tab last sent a request. Does not throw even if it cannot save it. */
export function saveLastSentAtMs(ms: number): void {
  try {
    sessionStorage.setItem(lastSentAtKey, String(ms));
  } catch {
    // When sessionStorage is unavailable, keep the sent time only in memory.
  }
}

const shownPopupsKey = 'madeleine_shown_popups';

/** Loads from sessionStorage the IDs of the popups shown in this tab, or returns an empty array if it cannot. */
export function loadShownPopupIDs(): string[] {
  try {
    return JSON.parse(
      sessionStorage.getItem(shownPopupsKey) ?? '[]',
    ) as string[];
  } catch {
    return [];
  }
}

/** Saves to sessionStorage the IDs of the popups shown in this tab. Does not throw even if it cannot save them. */
export function saveShownPopupIDs(ids: readonly string[]): void {
  try {
    sessionStorage.setItem(shownPopupsKey, JSON.stringify(ids));
  } catch {
    // When sessionStorage is unavailable, keep the IDs of the shown popups only in memory.
  }
}

const conditionEventNamesKey = 'madeleine_condition_event_names';

/** Loads from localStorage the event names used in behavior conditions, or returns an empty array if it cannot. */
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
 * Saves to localStorage the event names used in behavior conditions, so that other tabs of the same browser can use them.
 * Does not throw even if it cannot save them.
 */
export function saveConditionEventNames(names: readonly string[]): void {
  try {
    localStorage.setItem(conditionEventNamesKey, JSON.stringify(names));
  } catch {
    // When localStorage is unavailable, events used in behavior conditions are also batched for 1 second.
  }
}

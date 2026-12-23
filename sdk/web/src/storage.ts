import {
  fromJson,
  toJson,
  type DescMessage,
  type JsonValue,
  type MessageShape,
} from '@bufbuild/protobuf';

import {
  EventSchema,
  UserPropertySchema,
  type Event,
  type UserProperty,
} from './gen/madeleine/v1/collect_pb.js';

const key = 'madeleine_events';
const userPropertiesKey = 'madeleine_user_properties';

/**
 * Loads the saved events from sessionStorage.
 * Returns undefined if sessionStorage is unavailable, and an empty array if the string in sessionStorage cannot be deserialized into an array of events.
 */
export function loadEvents(): Event[] | undefined {
  return loadMessages(key, EventSchema);
}

/** Saves events to sessionStorage. Does not throw even if it cannot save them. */
export function saveEvents(events: readonly Event[]): void {
  saveMessages(key, EventSchema, events);
}

/** Loads the saved user properties not yet sent from sessionStorage, in the same way as loadEvents. */
export function loadUserProperties(): UserProperty[] | undefined {
  return loadMessages(userPropertiesKey, UserPropertySchema);
}

/** Saves the user properties not yet sent to sessionStorage. Does not throw even if it cannot save them. */
export function saveUserProperties(properties: readonly UserProperty[]): void {
  saveMessages(userPropertiesKey, UserPropertySchema, properties);
}

function loadMessages<Desc extends DescMessage>(
  key: string,
  schema: Desc,
): MessageShape<Desc>[] | undefined {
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
    return (JSON.parse(saved) as JsonValue[]).map(message =>
      fromJson(schema, message),
    );
  } catch {
    return [];
  }
}

function saveMessages<Desc extends DescMessage>(
  key: string,
  schema: Desc,
  messages: readonly MessageShape<Desc>[],
): void {
  try {
    sessionStorage.setItem(
      key,
      JSON.stringify(messages.map(message => toJson(schema, message))),
    );
  } catch {
    // When sessionStorage is unavailable or full, keep the messages only in memory.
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

const shownPopupsKey = 'madeleine_shown_popup_times';

/**
 * Loads from sessionStorage the display times (Unix time in milliseconds) of the popups shown in this tab, keyed by popup ID,
 * or returns an empty object if it cannot.
 */
export function loadShownPopups(): Record<string, number> {
  try {
    return JSON.parse(sessionStorage.getItem(shownPopupsKey) ?? '{}') as Record<
      string,
      number
    >;
  } catch {
    return {};
  }
}

/** Saves to sessionStorage the display times of the popups shown in this tab. Does not throw even if it cannot save them. */
export function saveShownPopups(shown: Readonly<Record<string, number>>): void {
  try {
    sessionStorage.setItem(shownPopupsKey, JSON.stringify(shown));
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

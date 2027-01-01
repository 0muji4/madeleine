/** The operator who has logged in. */
export interface Operator {
  name: string;
}

/** A popup in the list of registered popups. The times are in the time zone of the delivery server, such as 2026-12-20T00:00. */
export interface ListedPopup {
  id: string;
  headline: string;
  /** Empty when the popup is not shown on the website. */
  path: string;
  path_match: 'exact' | 'prefix';
  /** Empty when the popup is not shown in the iOS app. */
  ios_screen: string;
  /** Empty when the popup is not shown in the Android app. */
  android_screen: string;
  starts_at: string;
  ends_at: string;
  registered_at: string;
  /** 0 when the popup is shown only once to the same user. */
  redisplay_days: number;
  priority: string;
  audience: string;
  /** 0 when the popup is delivered to every user. */
  treatment_percent: number;
}

/** A popup as the form holds it. The numbers and the times are the strings in the inputs. */
export interface Popup {
  headline: string;
  body: string;
  /** Empty when the popup has no uploaded image. */
  image_hash: string;
  image_url: string;
  button_label: string;
  button_url: string;
  /** Empty when the button has the color of the template. */
  button_color: string;
  path: string;
  path_match: 'exact' | 'prefix';
  ios_screen: string;
  android_screen: string;
  starts_at: string;
  ends_at: string;
  shows_again: boolean;
  redisplay_days: string;
  priority: string;
  audience: Audience;
  compares: boolean;
  treatment_percent: string;
  conversion_event_name: string;
  conversion_window_days: string;
}

/** The conditions on users. A user must meet all of `shared` and all the conditions of at least one of `groups`. */
export interface Audience {
  shared: Condition[];
  groups: Condition[][];
}

export interface Condition {
  item: string;
  comparison: string;
  event_name: string;
  path: string;
  path_match: 'exact' | 'prefix';
  times: string;
  past_days: string;
  parameters: Parameter[];
  property_name: string;
  value: string;
  includes_no_value: boolean;
}

/** A condition on an event parameter. */
export interface Parameter {
  name: string;
  comparison: string;
  value: string;
  includes_no_value: boolean;
}

/** What the form for registering or changing a popup needs. */
export interface PopupFormData {
  popup: Popup;
  comparison_locked: boolean;
  conversion_locked: boolean;
  period_locked: boolean;
  property_names: string[];
  countries_unavailable: boolean;
}

/** The results of a popup. The texts are empty when there is nothing to say. */
export interface PopupResults {
  headline: string;
  conversion_event_name: string;
  conversion_window_days: number;
  groups: GroupResult[];
  /** The difference in conversion rates, such as "+2.0 points". */
  difference: string;
  /** Whether the sizes of the two groups differ by more than chance is likely to explain. */
  ratio_drifted: boolean;
  verdict: string;
  /** The time at which the verdict appears. */
  verdict_at: string;
}

export interface GroupResult {
  name: string;
  users: number;
  converted: number;
  rate: string;
}

/** The numbers of the live view. The times are in the time zone of the delivery server. */
export interface Live {
  at: string;
  active_users: number;
  users_per_minute: MinuteUsers[];
  pages: Count[];
  events: Count[];
  popups: PopupCounts[];
}

export interface MinuteUsers {
  minute: string;
  users: number;
}

export interface Count {
  name: string;
  count: number;
}

export interface PopupCounts {
  id: string;
  headline: string;
  displays: number;
  clicks: number;
  closes: number;
}

/** A user of a visitor ID, with the number of events and the time of the last one with this visitor ID in the period of the list. */
export interface ListedUser {
  visitor_id: string;
  /** Empty while no user is logged in. */
  user_id: string;
  events: number;
  last_event_at: string;
}

/** A page of the list of users. */
export interface UserList {
  /** The first and the last day of the period. */
  from: string;
  to: string;
  users: ListedUser[];
  /** The query of the next page. Empty on the last page. */
  next: string;
}

/** A page of the list of the events of a user or a visitor. */
export interface EventList {
  events: RecordedEvent[];
  /** The query of the next page. Empty on the last page. */
  next: string;
}

/** The times are in the time zone of the delivery server, such as 2026-12-20 00:00:00. */
export interface RecordedEvent {
  id: string;
  visitor_id: string;
  /** Empty while no user was logged in. */
  user_id: string;
  name: string;
  url: string;
  /** The event parameters as JSON. */
  params: string;
  occurred_at: string;
  received_at: string;
}

/** The result of importing a CSV file. */
export interface ImportResult {
  /** The reason why the file, or the rest of it, was not imported. Empty if the whole file was read. */
  message: string;
  imported: number;
  /** The number of rows that were not imported, which can be more than rows has. */
  rejected: number;
  rows: Array<{line: number; reason: string}>;
}

/** The error of a request without a valid session. */
export class LoggedOutError extends Error {
  constructor() {
    super('Your session has ended. Log in in another tab, and try again.');
  }
}

/** The error of a request with a value that the delivery server rejected. */
export class InvalidValueError extends Error {
  constructor(
    readonly field: string,
    message: string,
  ) {
    super(message);
  }
}

const hasJson = (response: Response) =>
  response.headers.get('Content-Type') === 'application/json';

/** Returns the error of a response without JSON. */
async function errorOf(response: Response): Promise<Error> {
  if (response.status === 401) {
    return new LoggedOutError();
  }
  return new Error(await response.text());
}

async function request(path: string, init?: RequestInit): Promise<Response> {
  const response = await fetch(path, init);
  if (response.ok) {
    return response;
  }
  if (hasJson(response)) {
    const {field, message} = await response.json();
    throw new InvalidValueError(field, message);
  }
  throw await errorOf(response);
}

/** Requests the JSON at path from the delivery server. */
export async function getJson<T>(path: string): Promise<T> {
  const response = await request(path);
  return response.json();
}

/** Sends body to the delivery server as JSON. */
export async function post(path: string, body: unknown): Promise<Response> {
  return request(path, {method: 'POST', body: JSON.stringify(body)});
}

/** Registers popup, or changes the popup with the ID id to it. */
export async function savePopup(
  popup: Popup,
  id: string | undefined,
): Promise<void> {
  const body = JSON.stringify(popup);
  if (id === undefined) {
    await request('/api/popups', {method: 'POST', body});
  } else {
    await request(`/api/popups/${id}`, {method: 'PUT', body});
  }
}

/** Stores image in the delivery server, and returns its hash. */
export async function uploadImage(image: File): Promise<string> {
  const response = await request('/api/images', {method: 'POST', body: image});
  const {hash} = await response.json();
  return hash;
}

/** Returns the sentence that describes audience. */
export async function describeAudience(audience: Audience): Promise<string> {
  const response = await post('/api/audience-sentence', audience);
  const {sentence} = await response.json();
  return sentence;
}

/** Imports the user properties in file. The result can say that the import stopped. */
export async function importUserProperties(file: File): Promise<ImportResult> {
  const response = await fetch('/api/user-properties', {
    method: 'POST',
    body: file,
  });
  if (!hasJson(response)) {
    throw await errorOf(response);
  }
  return response.json();
}

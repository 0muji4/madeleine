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
  /** 0 when the popup has no control group. */
  holdout_percent: number;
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
  holdout_percent: string;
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
  holdout_locked: boolean;
  conversion_locked: boolean;
  period_locked: boolean;
  property_names: string[];
  countries_unavailable: boolean;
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

async function request(path: string, init?: RequestInit): Promise<Response> {
  const response = await fetch(path, init);
  if (response.ok) {
    return response;
  }
  if (response.status === 401) {
    throw new LoggedOutError();
  }
  if (response.headers.get('Content-Type') === 'application/json') {
    const {field, message} = await response.json();
    throw new InvalidValueError(field, message);
  }
  throw new Error(await response.text());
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

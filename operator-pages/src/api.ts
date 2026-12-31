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

/** The error of a request without a valid session. */
export class LoggedOutError extends Error {}

/** Requests the JSON at path from the delivery server. */
export async function getJson<T>(path: string): Promise<T> {
  const response = await fetch(path);
  if (response.status === 401) {
    throw new LoggedOutError();
  }
  if (!response.ok) {
    throw new Error(await response.text());
  }
  return response.json();
}

/** Sends body to the delivery server as JSON. */
export async function post(path: string, body: unknown): Promise<Response> {
  const response = await fetch(path, {
    method: 'POST',
    body: JSON.stringify(body),
  });
  if (!response.ok) {
    throw new Error(await response.text());
  }
  return response;
}

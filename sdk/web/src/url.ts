/** URL のパスと、queryParams に含まれるクエリパラメータだけを残した文字列を返す。 */
export function recordedURL(
  url: Pick<URL, 'pathname' | 'search'>,
  queryParams: readonly string[],
): string {
  const kept = new URLSearchParams();
  for (const [key, value] of new URLSearchParams(url.search)) {
    if (queryParams.includes(key)) {
      kept.append(key, value);
    }
  }
  const query = kept.toString();
  return query === '' ? url.pathname : `${url.pathname}?${query}`;
}

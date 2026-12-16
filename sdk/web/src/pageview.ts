/**
 * Calls onPageView when the page opens and when the path or query of the URL changes.
 * It replaces pushState and replaceState of history and listens for popstate.
 */
export function observePageViews(onPageView: () => void): void {
  let last: string | undefined;
  const check = () => {
    // Following an in-page link changes only the fragment. Treat such a move as the same page view by not comparing fragments.
    const current = location.pathname + location.search;
    if (current === last) {
      return;
    }
    last = current;
    onPageView();
  };

  // pushState and replaceState change the URL without dispatching an event, so replace the methods to learn about the calls.
  for (const method of ['pushState', 'replaceState'] as const) {
    const original = history[method];
    history[method] = function (
      this: History,
      ...args: Parameters<History['pushState']>
    ) {
      original.apply(this, args);
      check();
    };
  }
  addEventListener('popstate', check);
  check();
}

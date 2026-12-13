/**
 * ページを開いたときと、URL のパスかクエリが変わったときに onPageView を呼ぶ。
 * history の pushState と replaceState を置き換え、popstate を監視する。
 */
export function observePageViews(onPageView: () => void): void {
  let last: string | undefined;
  const check = () => {
    // ページ内リンクで移動すると、フラグメントだけが変わる。この移動を同じページビューとして扱うため、フラグメントは比べない。
    const current = location.pathname + location.search;
    if (current === last) {
      return;
    }
    last = current;
    onPageView();
  };

  // pushState と replaceState は、URL を変えてもイベントを発生させないので、メソッドを置き換えて呼び出しを知る。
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

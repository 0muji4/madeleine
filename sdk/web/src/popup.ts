import type {Params} from './event.js';
import type {
  CollectResponse,
  Event,
  Popup,
} from './gen/madeleine/v1/collect_pb.js';
import {loadShownPopupIDs, saveShownPopupIDs} from './storage.js';

const style = `
.popup {
  all: initial;
  display: block;
  position: relative;
  padding: 24px;
  border-radius: 12px;
  background: #ffffff;
  color: #1f1f1d;
  font: 16px/1.6 system-ui, sans-serif;
}
h2 {
  margin: 0 40px 12px 0;
  font-size: 20px;
  line-height: 1.4;
}
p {
  margin: 0 0 16px;
  white-space: pre-wrap;
}
img {
  display: block;
  width: 100%;
  height: auto;
  margin: 0 0 16px;
  border-radius: 8px;
}
a {
  display: block;
  padding: 12px;
  border-radius: 8px;
  background: #c8352b;
  color: #ffffff;
  font-weight: 600;
  text-align: center;
  text-decoration: none;
}
button {
  position: absolute;
  top: 12px;
  right: 12px;
  width: 32px;
  height: 32px;
  padding: 0;
  border: none;
  background: none;
  color: inherit;
  font: 24px/1 system-ui, sans-serif;
  cursor: pointer;
}
dialog {
  width: min(90vw, 480px);
  padding: 0;
  border: none;
  background: none;
}
dialog::backdrop {
  background: rgb(0 0 0 / 0.5);
}
`;

/**
 * 配信サーバーがイベントごとに決めたポップアップを、そのイベントの発生から決められた時間が経過した時点で表示する。
 * 1 つのページに表示するポップアップは 1 つまでである。
 */
export class PopupScheduler {
  // 今いるページで発生したイベントの発生日時（UNIX 時間のミリ秒）を、イベント ID ごとに覚える。
  private pageEvents = new Map<string, number>();
  private shownOnPage = false;
  private timer: ReturnType<typeof setTimeout> | undefined;
  // 配信サーバーが popup_impression を記録するより先に、同じタブの次のページに同じポップアップが届くことがあるので、表示した ID をタブで覚える。
  private readonly shown = new Set(loadShownPopupIDs());

  /** track は、ポップアップの表示、クリック、閉じる操作をイベントとして送る。 */
  constructor(private readonly track: (name: string, params: Params) => void) {}

  /** ユーザーが今いるページで発生したイベントを受け取る。ページビューを受け取ると、前のページのポップアップを破棄する。 */
  eventOccurred(event: Event): void {
    if (event.name === 'page_view') {
      clearTimeout(this.timer);
      this.pageEvents = new Map();
      this.shownOnPage = false;
    }
    this.pageEvents.set(event.eventId, Number(event.occurredAtMs));
  }

  /**
   * response のうち、今いるページのイベントを契機とするポップアップを、契機となったイベントの発生から delayMs が経過した時点で表示する。
   * その時点より後に届いたときは、すぐに表示する。表示を待つポップアップがあれば、後から届いたものに替える。
   */
  receive(response: CollectResponse): void {
    for (const {eventId, popup, delayMs} of response.decisions) {
      const occurredAtMs = this.pageEvents.get(eventId);
      if (
        this.shownOnPage ||
        occurredAtMs === undefined ||
        popup === undefined ||
        this.shown.has(popup.popupId)
      ) {
        continue;
      }
      clearTimeout(this.timer);
      this.timer = setTimeout(
        () => this.show(popup),
        occurredAtMs + delayMs - Date.now(),
      );
    }
  }

  private show(popup: Popup): void {
    this.shownOnPage = true;
    this.shown.add(popup.popupId);
    saveShownPopupIDs([...this.shown]);
    showPopup(popup, name => this.track(name, {popup_id: popup.popupId}));
  }
}

function showPopup(popup: Popup, track: (name: string) => void): void {
  const host = document.createElement('madeleine-popup');
  const root = host.attachShadow({mode: 'open'});
  const css = document.createElement('style');
  css.textContent = style;

  const dialog = document.createElement('dialog');
  dialog.setAttribute('aria-labelledby', 'headline');
  // Web サイトの CSS で継承されたプロパティを、.popup の all: initial で打ち消す。
  const content = document.createElement('div');
  content.className = 'popup';
  const headline = document.createElement('h2');
  headline.id = 'headline';
  headline.textContent = popup.headline;
  content.append(headline);
  if (popup.body !== '') {
    const body = document.createElement('p');
    body.textContent = popup.body;
    content.append(body);
  }
  if (popup.imageUrl !== '') {
    const image = document.createElement('img');
    image.src = popup.imageUrl;
    image.alt = '';
    content.append(image);
  }
  const action = document.createElement('a');
  action.href = popup.buttonUrl;
  action.textContent = popup.buttonLabel;
  action.addEventListener('click', () => track('popup_click'));
  const close = document.createElement('button');
  close.type = 'button';
  close.autofocus = true;
  close.setAttribute('aria-label', '閉じる');
  close.textContent = '×';
  close.addEventListener('click', () => dialog.close());
  content.append(action, close);
  dialog.append(content);
  // showModal で開いた dialog は、Escape キーで閉じ、閉じると開く前にフォーカスがあった要素にフォーカスを戻す。
  dialog.addEventListener('close', () => {
    track('popup_close');
    host.remove();
  });

  root.append(css, dialog);
  document.body.append(host);
  dialog.showModal();
  track('popup_impression');
}

import type {
  CollectResponse,
  Event,
  Popup,
} from './gen/madeleine/v1/collect_pb.js';

const delayMs = 5000;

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

/** 配信サーバーがページビューごとに決めたポップアップを、ページビューの発生から 5 秒後に表示する。 */
export class PopupScheduler {
  private pageView: Event | undefined;
  private timer: ReturnType<typeof setTimeout> | undefined;

  /** ユーザーが開いたページのページビューを受け取る。前のページのポップアップは捨てる。 */
  pageViewed(event: Event): void {
    clearTimeout(this.timer);
    this.pageView = event;
  }

  /**
   * response のうち、ユーザーが今いるページのポップアップを、ページビューから 5 秒たった時点で表示する。
   * 5 秒より後に届いたときは、すぐに表示する。
   */
  receive(response: CollectResponse): void {
    const pageView = this.pageView;
    const popup = response.decisions.find(
      decision => decision.pageViewEventId === pageView?.eventId,
    )?.popup;
    if (pageView === undefined || popup === undefined) {
      return;
    }
    clearTimeout(this.timer);
    this.timer = setTimeout(
      () => {
        // 1 つのページビューにつき 1 回だけ表示するために、表示したページビューを忘れる。
        this.pageView = undefined;
        showPopup(popup);
      },
      Number(pageView.occurredAtMs) + delayMs - Date.now(),
    );
  }
}

function showPopup(popup: Popup): void {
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
  const close = document.createElement('button');
  close.type = 'button';
  close.autofocus = true;
  close.setAttribute('aria-label', '閉じる');
  close.textContent = '×';
  close.addEventListener('click', () => dialog.close());
  content.append(action, close);
  dialog.append(content);
  // showModal で開いた dialog は、Escape キーで閉じ、閉じると開く前にフォーカスがあった要素にフォーカスを戻す。
  dialog.addEventListener('close', () => host.remove());

  root.append(css, dialog);
  document.body.append(host);
  dialog.showModal();
}

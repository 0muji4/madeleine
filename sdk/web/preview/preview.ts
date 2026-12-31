// The script of the page in the previews. It draws the popup with the values that the page for registering or changing a popup sends.
import {type PopupContent, createPopupElements} from '../src/popup_elements.js';

const css = new CSSStyleSheet();
// The color is the one of a white page behind the backdrop of a popup.
css.replaceSync('body { margin: 24px 0; background: #808080; }');
document.adoptedStyleSheets = [css];

let shown: HTMLElement | undefined;

addEventListener('message', (event: MessageEvent<PopupContent>) => {
  if (event.origin !== location.origin) {
    return;
  }
  shown?.remove();
  if (Object.values(event.data).every(value => value === '')) {
    return;
  }
  const {host, dialog, action} = createPopupElements(event.data);
  const url = destination(event.data.buttonUrl);
  if (url === undefined) {
    action.removeAttribute('href');
  } else {
    action.href = url;
    action.target = '_blank';
    action.rel = 'noreferrer';
  }
  // showModal would move the focus out of the input in which the marketer is typing.
  dialog.open = true;
  document.body.append(host);
  shown = host;
});

/** Returns the URL that the button opens from the website, or undefined if the delivery server does not accept buttonUrl. */
function destination(buttonUrl: string): string | undefined {
  if (/^https:\/\//i.test(buttonUrl)) {
    return buttonUrl;
  }
  const origin = document.body.dataset.websiteOrigin!;
  // A path that starts with // points to another host, and browsers treat \ as /.
  return /^\/(?!\/)[^\\]*$/.test(buttonUrl) ? origin + buttonUrl : undefined;
}

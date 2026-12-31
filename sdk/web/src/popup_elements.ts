import type {Popup} from './gen/madeleine/v1/collect_pb.js';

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

/** The values of a popup that the user sees. The optional ones are empty when the popup does not have them. */
export type PopupContent = Pick<
  Popup,
  'headline' | 'body' | 'imageUrl' | 'buttonLabel' | 'buttonUrl'
>;

/**
 * Creates the elements that show a popup, without adding them to the page or opening the dialog.
 * The preview on the operator pages also uses it, so that a popup looks the same there and on the website.
 */
export function createPopupElements(popup: PopupContent) {
  const host = document.createElement('madeleine-popup');
  const root = host.attachShadow({mode: 'open'});
  // A Content Security Policy that restricts style-src disables style elements that scripts add, but not adopted stylesheets.
  const css = new CSSStyleSheet();
  css.replaceSync(style);
  root.adoptedStyleSheets = [css];

  const dialog = document.createElement('dialog');
  dialog.setAttribute('aria-labelledby', 'headline');
  // Reset the properties inherited from the website's CSS with all: initial on .popup.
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
  close.setAttribute('aria-label', 'Close');
  close.textContent = '×';
  content.append(action, close);
  dialog.append(content);
  root.append(dialog);
  return {host, dialog, action, close};
}

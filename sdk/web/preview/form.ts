// The script of the pages for registering and changing popups. It sends the entered values to the previews on the page.
import type {PopupContent} from '../src/popup_elements.js';

const form = document.querySelector<HTMLFormElement>('#popup')!;
const imageInput = form.querySelector<HTMLInputElement>('[name=image]')!;
let chosenImage: File | undefined;
let chosenImageUrl = '';

form.addEventListener('input', sendValues);
// Browsers fire pageshow after the previews load, and when the marketer comes back to the page, for which they keep the entered values.
addEventListener('pageshow', sendValues);

function sendValues(): void {
  const values = new FormData(form);
  const value = (name: string) => String(values.get(name) ?? '').trim();
  const content: PopupContent = {
    headline: value('headline'),
    body: value('body'),
    imageUrl: imageUrl(value),
    buttonLabel: value('button_label'),
    buttonUrl: value('button_url'),
  };
  for (const preview of form.querySelectorAll('iframe')) {
    preview.contentWindow!.postMessage(content, location.origin);
  }
}

/** Returns the URL of the entered image, or an empty string if there is none or the delivery server does not accept its URL. */
function imageUrl(value: (name: string) => string): string {
  const image = imageInput.files?.[0];
  // Keep the same URL while the same file is chosen, so that the image does not flicker at every key.
  if (image !== chosenImage) {
    URL.revokeObjectURL(chosenImageUrl);
    chosenImage = image;
    chosenImageUrl = image === undefined ? '' : URL.createObjectURL(image);
  }
  if (chosenImageUrl !== '') {
    return chosenImageUrl;
  }
  const url = value('image_url');
  if (url !== '') {
    return /^https:\/\//i.test(url) ? url : '';
  }
  const hash = value('image_hash');
  return hash === '' || value('remove_image') !== ''
    ? ''
    : `/madeleine/images/${hash}`;
}

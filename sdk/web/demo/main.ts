import {init, track} from '@madeleine/web';

init();

const path = document.querySelector('#path')!;
path.textContent = location.pathname;

document.querySelector('#add-to-cart')!.addEventListener('click', () => {
  track('add_to_cart', {item_id: location.pathname, price: 2980});
});

// Change the URL without reloading the page, to check that the SDK measures the page view.
document.querySelector('#next-page')!.addEventListener('click', () => {
  history.pushState(null, '', `/items/${Math.floor(Math.random() * 1000)}`);
  path.textContent = location.pathname;
});

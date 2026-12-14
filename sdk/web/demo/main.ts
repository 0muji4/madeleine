import {init, track} from '@madeleine/web';

init();

const path = document.querySelector('#path')!;
path.textContent = location.pathname;

document.querySelector('#add-to-cart')!.addEventListener('click', () => {
  track('add_to_cart', {item_id: location.pathname, price: 2980});
});

// ページを読み込み直さずに URL を変えて、SDK がページビューを計測することを確かめる。
document.querySelector('#next-page')!.addEventListener('click', () => {
  history.pushState(null, '', `/items/${Math.floor(Math.random() * 1000)}`);
  path.textContent = location.pathname;
});

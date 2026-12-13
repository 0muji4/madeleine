import {defineConfig} from 'vite';

export default defineConfig({
  server: {
    // Web サイトのロードバランサーと同じく、/madeleine/ で始まるパスへのリクエストを配信サーバーに転送する。
    proxy: {'/madeleine/': 'http://localhost:8080'},
  },
});

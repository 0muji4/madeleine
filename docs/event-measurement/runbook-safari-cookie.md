# Runbook: Safari でのビジター ID の Cookie の確認

## 準備（初回だけ）

リポジトリのルートで次を実行する。

```sh
brew install mkcert
mkcert -install
cd sdk/web/demo
mkcert localhost
```

`sdk/web/demo/vite.https.config.ts` を作る（コミットしない）。

```ts
import {readFileSync} from 'node:fs';
import {defineConfig} from 'vite';

export default defineConfig({
  server: {
    https: {cert: readFileSync('localhost.pem'), key: readFileSync('localhost-key.pem')},
    proxy: {'/madeleine/': 'http://localhost:8080'},
  },
});
```

Safari の「設定」>「詳細」で「Webデベロッパ用の機能を表示」をオンにする。

## 起動

ターミナル 1（リポジトリのルート）：

```sh
docker compose up -d
TZ=Asia/Tokyo DATABASE_URL=postgres://madeleine:madeleine@localhost:5432/madeleine WEBSITE_ORIGIN=https://localhost:5173 go run ./cmd/madeleine-server
```

ターミナル 2（リポジトリのルート）：

```sh
cd sdk/web
npm ci && npm run build
cd demo && npm ci
npx vite --config vite.https.config.ts
```

## Safari での操作

1. `https://localhost:5173/items/123` を開く。
2. 新しいタブで `https://localhost:5173/madeleine/` を開き、Web インスペクタ（「開発」>「Webインスペクタを表示」）の「ストレージ」>「Cookie」で、`madeleine_vid` の値と有効期限を控える。
3. 1 分待つ。
4. 1 のタブで Web インスペクタの「ネットワーク」を開き、「カートに入れる」を押す。
5. `events` のリクエストの Cookie と、レスポンスの Set-Cookie の `madeleine_vid` が、2 で控えた値と同じであることを見る。
6. 2 のタブを再読み込みし、`madeleine_vid` が 1 つだけで、値が変わらず、有効期限が延びている（約 400 日後で、7 日後ではない）ことを見る。
7. `http://127.0.0.1:8081/visitors?from=<今日の日付>&to=<今日の日付>`（日付は `2026-12-14` の形）を開き、ビジター ID が 1 つだけで、そのページに `page_view` と `add_to_cart` の 2 件があることを見る。

Safari の表示が英語のときは、「開発」は Develop、「Webインスペクタを表示」は Show Web Inspector、「ストレージ」>「Cookie」は Storage > Cookies、「ネットワーク」は Network である。

## 本番環境での操作

1. Web サイトのページを開き、イベントを送る操作をする。
2. 上の 2〜6 を、Web サイトの `/madeleine/` で同じように行う。

## 後片付け

ターミナル 1 と 2 を Control + C で止めてから、リポジトリのルートで次を実行する。

```sh
docker compose stop
rm sdk/web/demo/vite.https.config.ts sdk/web/demo/localhost.pem sdk/web/demo/localhost-key.pem
```

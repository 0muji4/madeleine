# Runbook: Checking the visitor ID cookie in Safari

## Preparation (first time only)

Run the following at the root of the repository.

```sh
brew install mkcert
mkcert -install
cd sdk/web/demo
mkcert localhost
```

Create `sdk/web/demo/vite.https.config.ts` (do not commit it).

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

In Safari, go to Settings > Advanced and turn on "Show features for web developers".

## Start

Terminal 1 (at the root of the repository):

```sh
docker compose up -d
TZ=Asia/Tokyo DATABASE_URL=postgres://madeleine:madeleine@localhost:5432/madeleine OPERATOR_ORIGIN=http://localhost:8081 WEBSITE_ORIGIN=https://localhost:5173 go run ./cmd/madeleine-server
```

Terminal 2 (at the root of the repository):

```sh
cd sdk/web
npm ci && npm run build
cd demo && npm ci
npx vite --config vite.https.config.ts
```

## Steps in Safari

1. Open `https://localhost:5173/items/123`.
2. In a new tab, open `https://localhost:5173/madeleine/`. In the Web Inspector (Develop > Show Web Inspector), go to Storage > Cookies and note the value and expiration date of `madeleine_vid`.
3. Wait 1 minute.
4. In the tab from step 1, open Network in the Web Inspector and click "Add to cart".
5. Check that `madeleine_vid` in the Cookie of the `events` request and in the Set-Cookie of the response is the same value that you noted in step 2.
6. Reload the tab from step 2. Check that there is only one `madeleine_vid`, that its value has not changed, and that its expiration date has been extended (to about 400 days later, not 7 days later).
7. In Chrome, Edge or Firefox, log in to the operator pages as in [Quick start](../../README.md#quick-start), and open `http://localhost:8081/visitors?from=<today's date>&to=<today's date>` (dates in the form `2026-12-14`). Check that there is only one visitor ID and that its page shows two events, `page_view` and `add_to_cart`.

These steps use the menu names of Safari's English interface: Develop, Show Web Inspector, Storage > Cookies, and Network.

## Steps in the production environment

1. Open a page of the website and perform an action that sends an event.
2. Perform steps 2 to 6 above in the same way at `/madeleine/` on the website.

## Cleanup

Stop terminals 1 and 2 with Control + C, and then run the following at the root of the repository.

```sh
docker compose stop
rm sdk/web/demo/vite.https.config.ts sdk/web/demo/localhost.pem sdk/web/demo/localhost-key.pem
```

# Madeleine

Web サイトとアプリのユーザーの行動を記録し、その行動を配信条件にしてポップアップを配信する、Web 接客のための SDK と配信サーバーです。

名前はプルーストの『失われた時を求めて』のマドレーヌに由来します。マドレーヌを口にした瞬間に過去の記憶がよみがえるように、このプロダクトはユーザーのある行動をきっかけに、蓄積した行動をもとにした接客を出します。

## 構成

```
madeleine/
├── go.mod                   Go のモジュール（github.com/0muji4/madeleine）
├── compose.yaml             開発用の PostgreSQL（Docker Compose）
├── cmd/
│   └── madeleine-server/    配信サーバーの main パッケージ
├── internal/                配信サーバーの処理を実装するパッケージ（実装に合わせて追加する）
│   └── gen/                 proto/ から生成した Go のコード
├── proto/                   SDK と配信サーバーがやり取りするメッセージの定義（Protocol Buffers）
└── sdk/
    └── web/                 Web サイトに組み込む SDK（TypeScript）
        └── demo/            SDK から配信サーバーまでを手元で動かす Vite のデモ
```

配信サーバーのコードは Go 公式の「Organizing a Go module」のサーバープロジェクトの構成に従う。配信サーバーのロジックは `internal/` に置き、他のモジュールから import できないようにする。コマンドは `cmd/` に置き、Go 以外のコードを置く `sdk/` と分ける。

SDK は Google TypeScript Style Guide に従う。`npm run lint` で gts による静的解析を行い、`npm run fix` でコードを整形する。

## 開発

配信サーバーは `go.mod` の `toolchain` に指定したバージョンの Go でビルドする。手元の Go のバージョンが古い場合は、`go` コマンドが指定したバージョンを自動でダウンロードする。

```sh
go build ./...
go vet ./...
go test ./...
```

配信サーバーはイベントを PostgreSQL に記録する。開発用の PostgreSQL は Docker Compose で起動する。初めて起動すると、配信サーバーが使う `madeleine` データベースができる。配信サーバーは、`DATABASE_URL` の PostgreSQL に接続し、適用していないマイグレーションを適用する。マイグレーションファイルは、goose の形式で書き、`internal/migration` に置く。マイグレーションには Down を書かない。配信サーバーは起動時に Up だけを適用するので、Down は実行されず、テストでも確かめられない。また、テーブルや列を消すマイグレーションでは、Down を書いても消したデータは戻らない。スキーマの変更を取り消すときは、元に戻す新しいマイグレーションを足す。Down がないので、`goose down` も使わない。Down のないマイグレーションに `goose down` を実行すると、goose はスキーマを変えずにバージョンの記録だけを消す。すると、次に起動した配信サーバーが同じマイグレーションをもう一度適用し、失敗する。PostgreSQL への接続の数の上限は、`DATABASE_URL` の `pool_max_conns`（例：`?pool_max_conns=10`）で指定する。

配信サーバーは、イベントを `:8080` で受ける。リクエストの読み込みとレスポンスの書き込みのタイムアウトは `READ_TIMEOUT` と `WRITE_TIMEOUT`（既定はどちらも `10s`）で、アイドル状態の接続を閉じるまでの時間は `IDLE_TIMEOUT`（既定は `75s`）で指定する。`IDLE_TIMEOUT` は、前段のロードバランサーのアイドルタイムアウトより長くする。配信サーバーは、Origin ヘッダーが `WEBSITE_ORIGIN`（例：`https://www.example.com`）と一致するリクエストだけを受け付ける。配信サーバーは、担当者がアップロードしたポップアップの画像も、`:8080` の `/madeleine/images/<ハッシュ>` で返す。 `LOG_LEVEL=DEBUG` で起動すると、配信サーバーは、イベントのリクエストを受け付けてからレスポンスを返すまでの時間を、リクエストごとにログに記録する。

配信サーバーは、運用者向けのページを `OPERATOR_ADDR`（既定は `127.0.0.1:8081`）で提供する。運用者向けのページには、記録したイベントを参照するページ（`/visitors`）、担当者がポップアップを登録するページ（`/popups`）、過去 30 分間のアクティブユーザー数とイベント数を示すライブビュー（`/live`）がある。参照のページで指定する日付、ポップアップの配信期間の日時、ライブビューの時刻は、`TZ`（例：`TZ=Asia/Tokyo`）のタイムゾーンで扱う。これらのページには認証がないので、配信サーバーはループバックアドレスでだけ提供し、別のオリジンから送られたフォームを受け付けない。サーバーで動かすときは、SSH などのポートフォワーディングでこのポートを手元に転送して開く。

ポップアップの画像は、アップロードする代わりに、メディアの配信先にある画像の `https` で始まる URL でも指定できる。URL で指定した画像を使う Web サイトが Content Security Policy で画像の読み込み元を制限しているときは、`img-src` にメディアの配信先のドメインを加える。アップロードした画像は、Web サイトと同じオリジンの `/madeleine/images/` から読み込まれるので、`img-src` に `'self'` があればよい。

```sh
docker compose up -d
DATABASE_URL=postgres://madeleine:madeleine@localhost:5432/madeleine WEBSITE_ORIGIN=http://localhost:5173 go run ./cmd/madeleine-server
```

PostgreSQL に接続するテストには `integration` タグを付けているので、`go test ./...` では実行しない。これらのテストは、`internal/pgtest` でテストごとに新しいデータベースを作るので、並行して実行できる。新しいデータベースは、マイグレーションを適用したテンプレートのデータベースから複製する。テストが成功するとデータベースを削除し、失敗すると調べられるように残す。接続先の PostgreSQL は `MADELEINE_TEST_DATABASE_URL` で変えられる。接続するユーザーには、データベースを作る権限が要る。

```sh
go test -tags integration ./...
```

SDK の静的解析、型チェック、テスト、ビルドは `sdk/web` で実行する。

```sh
npm ci
npm run lint
npm run typecheck
npm test
npm run build
```

SDK は npm のパッケージ `@madeleine/web` として作る。Web サイトは、SDK を自身のコードと一緒にビルドし、`import {init, track} from '@madeleine/web'` で使う。`sdk/web` で `npm pack` を実行すると、ビルドしたパッケージのファイル（`madeleine-web-0.0.0.tgz`）ができる。Web サイトのプロジェクトでは、このファイルを `npm install` する。

ログイン中のページでは、Web サイトは、会員のユーザー ID を `init({userId})` に渡す。ページを読み込み直さずにログインやログアウトをする Web サイトは、そのときに `setUserId` を呼ぶ。配信サーバーは、渡されたユーザー ID を確かめずに使うので、ユーザー ID には、メールアドレスや連番ではなく、推測しにくい会員ごとの ID を使う。

`sdk/web/demo` の Vite のデモは、`/madeleine/` で始まるパスへのリクエストを手元の配信サーバーに転送し、SDK から配信サーバーまでを通して動かす。配信サーバーは `WEBSITE_ORIGIN=http://localhost:5173` で起動しておく。デモのページ（`http://localhost:5173/items/123` など）を開いてボタンを押すと、イベントが記録される。記録したイベントは、参照のページで確かめられる。

```sh
(cd sdk/web && npm ci && npm run build)
cd sdk/web/demo
npm ci
npm run dev
```

SDK と配信サーバーがやり取りするメッセージは `proto/` に Protocol Buffers で定義する。定義を変更したら、`sdk/web` で次のコマンドを実行し、Go のコード（`internal/gen/`）と TypeScript のコード（`sdk/web/src/gen/`）を生成し直す。生成したコードもコミットする。

```sh
npm run generate
```

`proto/testdata/` には Go と TypeScript でそれぞれシリアライズしたメッセージを置く。両方のテストが両方のファイルをデシリアライズし、2 つの言語の生成コードが同じバイナリを読み書きできることを確かめる。メッセージを変更したら、次のコマンドでファイルを作り直す。

```sh
go test ./proto/ -update
(cd sdk/web && UPDATE_FIXTURES=1 npm test)
```

GitHub Actions は PR と main への push のたびにこれらのコマンドを実行する。生成したコードが `proto/` の定義と一致していることも確かめる。

## 設計文書

合意した設計文書を `docs/` に置く。次の順に読む。

1. [Web接客の業務とその問題](docs/01-problems.md)
2. [Web接客ツール](docs/02-web-engagement-tools.md)
3. [提案するプロダクト](docs/03-product.md)
4. イベントの計測
   - [PRD: イベントの収集](docs/event-measurement/prd-collection.md)、[DD: イベントの収集](docs/event-measurement/dd-collection.md)
   - [PRD: イベントの記録](docs/event-measurement/prd-recording.md)、[DD: イベントの記録](docs/event-measurement/dd-recording.md)
   - [PRD: イベントの保持と参照](docs/event-measurement/prd-retention-and-reference.md)、[DD: イベントの保持と参照](docs/event-measurement/dd-retention-and-reference.md)
   - [PRD: 受付の保護](docs/event-measurement/prd-protection.md)、[DD: 受付の保護](docs/event-measurement/dd-protection.md)
   - [Runbook: Safari でのビジター ID の Cookie の確認](docs/event-measurement/runbook-safari-cookie.md)
5. ポップアップ
   - [PRD: ポップアップの登録](docs/popup/prd-registration.md)、[DD: ポップアップの登録](docs/popup/dd-registration.md)
   - [PRD: ポップアップの表示](docs/popup/prd-display.md)、[DD: ポップアップの表示](docs/popup/dd-display.md)
6. 配信条件
   - [PRD: セッション内の配信条件](docs/delivery-conditions/prd-in-session.md)、[DD: セッション内の配信条件](docs/delivery-conditions/dd-in-session.md)
   - [PRD: セッションをまたぐ配信条件](docs/delivery-conditions/prd-cross-session.md)、[DD: セッションをまたぐ配信条件](docs/delivery-conditions/dd-cross-session.md)
7. ライブビュー
   - [PRD: ライブビュー](docs/live-view/prd-live-view.md)、[DD: ライブビュー](docs/live-view/dd-live-view.md)
8. ユーザーIDの紐付け
   - [PRD: ユーザーIDの紐付け](docs/user-id/prd-user-id.md)、[DD: ユーザーIDの紐付け](docs/user-id/dd-user-id.md)

## Issue、ブランチ、PR、コミットメッセージ

Issue のタイトル、PR のタイトル、コミットメッセージは、Go プロジェクトの書式の件名に合わせ、3 つとも同じ 1 行にする。コミットメッセージには件名だけを書く。

```
sdk/web: send events in batches of up to 1 second
```

- コロンの前に変更したディレクトリを書く。2 か所にまたがるときはコンマで並べ（`server, sdk/web:`）、リポジトリ全体に関わるときは `all:` とする。
- コロンの後は「This change modifies Madeleine to ___」の空欄を埋める語句にする。動詞は小文字で始め、末尾にピリオドを付けない。
- 件名は末尾に付く PR 番号（` (#12)`）を含めて 76 文字以内にする。
- ブランチ名は `<Issue 番号>-<内容>`（たとえば `10-send-events-in-batches`）とする。
- PR は squash merge で取り込む。Issue を閉じる PR では、本文に `Fixes #番号` を書く。
- Issue と PR の本文は日本語で書く。

# Madeleine

Web サイトとアプリのユーザーの行動を記録し、その行動を配信条件にしてポップアップを配信する、Web 接客のための SDK と配信サーバーです。

名前は、プルーストの『失われた時を求めて』のマドレーヌに由来します。マドレーヌを口にした瞬間に過去の記憶がよみがえるように、このプロダクトは、ユーザーのある行動をきっかけに、蓄積した行動をもとにした接客を出します。

## 構成

```
madeleine/
├── go.mod                   Go のモジュール（github.com/0muji4/madeleine）
├── cmd/
│   └── madeleine-server/    配信サーバーの main パッケージ
├── internal/                配信サーバーの処理を実装するパッケージ（実装に合わせて追加する）
│   └── gen/                 proto/ から生成した Go のコード
├── proto/                   SDK と配信サーバーがやり取りするメッセージの定義（Protocol Buffers）
└── sdk/
    └── web/                 Web サイトに組み込む SDK（TypeScript）
```

配信サーバーのコードは、Go 公式の「Organizing a Go module」のサーバープロジェクトの構成に従う。配信サーバーのロジックは `internal/` に置き、他のモジュールから import できないようにする。コマンドは `cmd/` に置き、Go 以外のコードを置く `sdk/` と分ける。

SDK は、Google TypeScript Style Guide に従う。`npm run lint` で gts による静的解析を行い、`npm run fix` でコードを整形する。

## 開発

配信サーバーは、`go.mod` の `toolchain` に指定したバージョンの Go でビルドする。手元の Go のバージョンが古い場合は、`go` コマンドが指定したバージョンを自動でダウンロードする。

```sh
go build ./...
go vet ./...
go test ./...
```

SDK の静的解析、型チェック、テスト、ビルドは、`sdk/web` で実行する。

```sh
npm ci
npm run lint
npm run typecheck
npm test
npm run build
```

SDK と配信サーバーがやり取りするメッセージは、`proto/` に Protocol Buffers で定義する。定義を変更したら、`sdk/web` で次のコマンドを実行し、Go のコード（`internal/gen/`）と TypeScript のコード（`sdk/web/src/gen/`）を生成し直す。生成したコードもコミットする。

```sh
npm run generate
```

`proto/testdata/` には、Go と TypeScript でそれぞれシリアライズしたメッセージを置く。両方のテストが両方のファイルをデシリアライズし、2 つの言語の生成コードが同じバイナリを読み書きできることを確かめる。メッセージを変更したら、次のコマンドでファイルを作り直す。

```sh
go test ./proto/ -update
(cd sdk/web && UPDATE_FIXTURES=1 npm test)
```

GitHub Actions は、PR と main への push のたびに、これらのコマンドを実行する。生成したコードが `proto/` の定義と一致していることも確かめる。

## 設計文書

- [Web 接客ツールの個人開発（問題・Web 接客ツールとは・提案するプロダクト）](https://claude.ai/artifact/FWMUKjuPqW9EKPHs1ZAhPN)
- [機能1 イベントの計測（1-1 収集、1-2 記録、1-3 保持と参照の PRD と DD）](https://claude.ai/artifact/6mHgD6aZX5aTPBnLqQs27c)

## Issue、ブランチ、PR、コミットメッセージ

Issue のタイトル、PR のタイトル、コミットメッセージは、Go プロジェクトの書式の件名に合わせ、3 つとも同じ 1 行にする。コミットメッセージには、件名だけを書く。

```
sdk/web: send events in batches of up to 1 second
```

- コロンの前に、変更したディレクトリを書く。2 か所にまたがるときはコンマで並べ（`server, sdk/web:`）、リポジトリ全体に関わるときは `all:` とする。
- コロンの後は、「This change modifies Madeleine to ___」の空欄を埋める語句にする。動詞は小文字で始め、末尾にピリオドを付けない。
- 件名は、末尾に付く PR 番号（` (#12)`）を含めて 76 文字以内にする。
- ブランチ名は、`<Issue 番号>-<内容>`（たとえば `10-send-events-in-batches`）とする。
- PR は squash merge で取り込む。Issue を閉じる PR は、PR の本文に `Fixes #番号` を書く。
- Issue と PR の本文は、日本語で書く。

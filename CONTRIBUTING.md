# Contributing to Madeleine

## Repository layout

```
madeleine/
├── cmd/madeleine-server/  The delivery server's main package
├── internal/              The packages that implement the delivery server
│   └── gen/               Go code generated from proto/
├── operator-pages/        The script that draws the operator pages (TypeScript, React and Material UI)
├── proto/                 The messages between the SDK and the delivery server (Protocol Buffers)
├── sdk/web/               The SDK for websites (TypeScript)
│   └── demo/              A Vite demo site that runs the SDK against a local delivery server
├── sdk/ios/               The SDK for iOS apps (Swift)
│   └── demo/              An Xcode app that uses the local Swift package
├── sdk/android/           The SDK for Android apps (Kotlin)
│   ├── madeleine/         The SDK library module
│   └── demo/              An app that uses the local SDK module
├── Package.swift          The Swift package of the iOS SDK
├── docs/                  Guides and design documents
└── compose.yaml           PostgreSQL for development
```

## Code style

The delivery server follows the Google Go Style Guide, and its layout follows the server project layout of the Go documentation "Organizing a Go module". The delivery server's logic is in `internal/`, so other modules cannot import it. Commands are in `cmd/`, apart from the non-Go code in `sdk/`.

The SDK and the operator pages follow the Google TypeScript Style Guide. `npm run lint` checks the code with gts, and `npm run fix` formats it.

## Building and testing the delivery server

The delivery server builds with the Go version in the `toolchain` line of `go.mod`. If your Go is older, the `go` command downloads that version.

```sh
go build ./...
go vet ./...
go test ./...
```

The tests that connect to PostgreSQL have the `integration` build tag, so `go test ./...` does not run them. Start PostgreSQL with `docker compose up -d` and run them with the tag:

```sh
go test -tags integration ./...
```

`internal/pgtest` creates a new database for each of these tests, so they can run in parallel. It copies each new database from a template database with the migrations applied. It drops the database when the test passes and keeps it for investigation when the test fails. `MADELEINE_TEST_DATABASE_URL` changes the PostgreSQL the tests connect to. The connecting user needs the privilege to create databases.

## Migrations

The delivery server applies the migrations it has not applied yet when it starts. Migrations are goose files in `internal/migration`.

Migrations have no Down section. The delivery server applies only Up at startup, so a Down section would never run and no test could check it. A Down section of a migration that drops a table or a column cannot restore the dropped data either. To undo a schema change, add a new migration that reverts it.

Do not run `goose down`. On a migration without a Down section, `goose down` removes the version record without changing the schema. The next start of the delivery server then applies the same migration again and fails.

## Building and testing the SDK

Run the static analysis, type check, tests and build in `sdk/web`:

```sh
npm ci
npm run lint
npm run typecheck
npm test
npm run build
```

The Vite demo in `sdk/web/demo` forwards requests for paths starting with `/madeleine/` to the local delivery server, so it runs the SDK end to end. Start both as in [Quick start](README.md#quick-start). To check the visitor ID cookie in Safari, follow [the runbook](docs/event-measurement/runbook-safari-cookie.md).

The mobile demos in `sdk/ios/demo` and `sdk/android/demo` also run the SDK against the local delivery server, at `localhost:8080` from the iOS Simulator and at `10.0.2.2:8080` from the Android Emulator. To start them and check the SDKs, follow [the runbook](docs/mobile-sdk/runbook-demo-apps.md).

## Changing the operator pages

The script in `operator-pages/` draws the login screen, the page for registering a passkey, the menu, the list of popups, and the pages for registering and changing popups. Templates in `internal/` still draw the other pages. The delivery server embeds the bundled script and the licenses of the packages in it from `internal/operator/static/operator/`. After changing the script, run these commands in `operator-pages` to check it and to bundle the two files again, and commit them too:

```sh
npm ci
npm run lint
npm run typecheck
npm run build
npm test
```

`npm test` also checks that the two files match the code.

## Changing the preview of popups

The pages for registering and changing popups draw the preview with the code in `sdk/web/preview/` and with `sdk/web/src/popup_elements.ts`, which the SDK also uses. The delivery server embeds this code as `internal/popup/static/preview.js`. After changing it, run this command in `sdk/web` to bundle the file again, and commit it too:

```sh
npm run build:preview
```

`npm test` checks that the file matches the code.

## Changing the messages

The messages between the SDK and the delivery server are defined with Protocol Buffers in `proto/`. After changing a definition, run this command in `sdk/web` to regenerate the Go code (`internal/gen/`) and the TypeScript code (`sdk/web/src/gen/`), and commit the generated code too:

```sh
npm run generate
```

`proto/testdata/` holds a message serialized by Go and one serialized by TypeScript. The tests of both languages deserialize both files, which checks that the generated code of the two languages reads and writes the same binary. After changing a message, recreate the files:

```sh
go test ./proto/ -update
(cd sdk/web && UPDATE_FIXTURES=1 npm test)
```

GitHub Actions runs these commands on every pull request and every push to main. It also checks that the generated code matches the definitions in `proto/`.

## Issues, branches, pull requests and commit messages

The issue title, the pull request title and the commit message are the same single line, in the subject format of the Go project. A commit message has only the subject.

```
sdk/web: send events in batches of up to 1 second
```

- Before the colon, write the directory that the change modifies. For a change in two places, separate them with a comma (`server, sdk/web:`). For a change to the whole repository, write `all:`.
- After the colon, write a phrase that completes the sentence "This change modifies Madeleine to ___". Start it with a lowercase verb and do not end it with a period.
- Keep the subject within 76 characters, including the pull request number that squash merging appends (` (#12)`).
- Name the branch `<issue number>-<summary>`, for example `10-send-events-in-batches`.
- Pull requests are squash merged. A pull request that closes an issue has `Fixes #<number>` in its body.
- Write issue and pull request bodies in English.

# Madeleine

[![CI](https://github.com/0muji4/madeleine/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/0muji4/madeleine/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/0muji4/madeleine)](LICENSE)
![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-3178C6?logo=typescript&logoColor=white)
![Swift](https://img.shields.io/badge/Swift-F05138?logo=swift&logoColor=white)
![Kotlin](https://img.shields.io/badge/Kotlin-7F52FF?logo=kotlin&logoColor=white)
![Status](https://img.shields.io/badge/Status-Active-brightgreen)

Madeleine is an open source web engagement tool. Its SDKs record what users do on your website and in your iOS and Android apps, and its delivery server, which you run yourself, shows popups to users based on that behavior.

![A user clicks "Add to cart" on the demo site, and a coupon popup appears](docs/images/demo.gif)

The name comes from the madeleine in Proust's *In Search of Lost Time*. A taste of a madeleine brings back the narrator's past. In the same way, one action of a user triggers an engagement based on the behavior that the user has built up.

## Features

- **Event measurement.** The SDKs measure page views on the website, screen views in the apps, and custom events, and send them to the delivery server. The delivery server records each event in PostgreSQL once, even when an SDK sends it again.
- **Operator pages with passkeys.** Marketers and engineers open the operator pages in the browsers of their own devices and log in with passkeys, so there are no passwords to guess or to enter on a fake login page.
- **Popups without a release.** Marketers register popups on the operator pages: a headline, a body, an image and a button, with the delivery period and the places to show them on: pages of the website and screens of the iOS and Android apps. Before registering a popup, they check in a preview how it looks on a computer and on a smartphone, and where its button leads.
- **Audiences.** Marketers choose the users who see a popup by their behavior, first-use time, language, country, app version and user properties. Some conditions can be required of every user, and others can be put in "or" groups, of which a user needs to match one. The operator pages describe the audience in a sentence.
- **Behavior conditions.** A condition can require that a user caused an event or viewed a page a given number of times, in this session or in the past 1 to 30 days. An event condition can also require values of the event's parameters, such as a category or a price range.
- **Linking user IDs.** When the website or an app passes the ID of a logged-in member, the delivery server counts that member's behavior across browsers, apps and devices.
- **User properties.** A condition can require values of attributes of users, such as a plan, a membership rank or the time of registration. The website and the apps set them through the SDKs, your servers set them by user ID, and marketers import them from CSV files.
- **Live view.** The operator pages show the active users, the pages they are on, and the events of the past 30 minutes.
- **Control groups and conversion rates.** A popup can hold out a percentage of the users who match its delivery conditions. Its results page compares the conversion rates of the two groups and, after the delivery period and the conversion window have passed, shows whether the popup raised or lowered the conversion rate. It also tells when the ratio of the two groups drifts from the registered percentage.

## Quick start

You need Docker, Go and Node.js 26. The `go` command downloads the Go version in `go.mod` if your Go is older.

Start PostgreSQL and the delivery server:

```sh
git clone https://github.com/0muji4/madeleine.git
cd madeleine
docker compose up -d
until docker compose exec postgres pg_isready -h 127.0.0.1 -U madeleine; do sleep 1; done
export DATABASE_URL=postgres://madeleine:madeleine@localhost:5432/madeleine OPERATOR_ORIGIN=http://localhost:8081 WEBSITE_ORIGIN=http://localhost:5173
go run ./cmd/madeleine-server
```

In another terminal, add yourself as an operator:

```sh
cd madeleine
export DATABASE_URL=postgres://madeleine:madeleine@localhost:5432/madeleine OPERATOR_ORIGIN=http://localhost:8081
go run ./cmd/madeleine-server operator add "Your name"
```

Open the URL that the command prints in Chrome, Edge or Firefox, register a passkey, and log in with it. Safari does not store the session cookie of http://localhost.

In the same terminal, build the SDK and start the demo site:

```sh
cd sdk/web
npm ci
npm run build
cd demo
npm ci
npm run dev
```

Then show a popup:

1. Open http://localhost:8081/popups/new and register a popup. Set the target page path to `/items/` with prefix match, and set a delivery period that includes the current time. In the shared conditions of the audience, choose "Number of events" and press "Add a condition". In the row, enter `add_to_cart` as the event name and `1` as the times, and choose "At least". Then press "Register".
2. Open http://localhost:5173/items/123 and click "Add to cart". The popup appears.

The recorded events are at http://localhost:8081/visitors, and the live view is at http://localhost:8081/live.

## Adding the SDK

Each SDK sends events to the delivery server under the origin of your website. Configure the website's load balancer to forward requests under `/madeleine/` to port 8080 of the delivery server.

In every SDK:

- Event names that start with `popup_` are reserved for the popups that the SDK shows.
- The delivery server uses the user ID without verifying it. Use an ID that is hard to guess, not an email address or a sequential number.
- While a suppression started with `startPopupSuppression` continues, the SDK discards the popups that arrive and sends neither `popup_impression` nor `popup_holdout`. The SDK suppresses popups until every identifier passed to `startPopupSuppression` is passed to `endPopupSuppression`, so include the name of the component in the identifier. On a website, a suppression ends when the page is reloaded. In an app, it ends when the app exits.

### Website

The SDK is the npm package `@madeleine/web`. It is not published to the npm registry yet. Run `npm pack` in `sdk/web` to build `madeleine-web-0.0.0.tgz`, and `npm install` that file in your website's project.

```ts
import {
  endPopupSuppression,
  init,
  setUserId,
  setUserProperty,
  startPopupSuppression,
  track,
} from '@madeleine/web';

// Call init once each time a page loads. On pages where a member is logged in, pass the member's user ID.
init({userId: currentMember?.id, queryParams: ['utm_source']});

// Measure a custom event. Use it as a behavior condition by its name.
track('add_to_cart', {item_id: 'A-1001', price: 2980});

// When the website learns or changes an attribute of the user, set it as a user property. Pass null to clear it.
setUserProperty('plan', 'free');
setUserProperty('registered_at', new Date());

// When the member logs out without a page load, remove the user ID.
setUserId();

// Suppress popups while a payment sheet is open.
startPopupSuppression('checkout_sheet');
endPopupSuppression('checkout_sheet');
```

- The SDK sends events to `/madeleine/v1/events` and loads uploaded popup images from `/madeleine/images/`, both on the website's own origin.
- The SDK removes the query from URLs before it sends them, except for the parameters listed in `queryParams`.
- A popup image can also be a URL starting with `https` on your media host. If your website restricts images with a Content Security Policy, add that host to `img-src`. Uploaded images come from the website's own origin, so `'self'` covers them.

### iOS and Android apps

Pass the origin of your website to `configure`. The app's SDK sends events to `/madeleine/app/v1/events` under it. Call `start` at every launch, after the app knows whether a user is logged in, because the SDK holds the events until then.

- The SDK measures a screen view each time another screen comes to the front, with the class name of the screen as the screen name.
- The SDK generates a visitor ID at the first launch and stores it in a directory excluded from backups. Reinstalling the app gives it a new visitor ID.
- The SDK keeps the events that it could not send for up to 72 hours, and sends them when the device connects to a network, when the app launches and when the app moves to the background.
- To show a popup in an app, check the app on the operator pages and enter the screen name. The SDK draws the popup over the screen where the triggering event occurred, if that screen is still in front. A button URL that is a path opens that page of the website, and a custom URL scheme opens a screen of the app.

#### iOS

The iOS SDK is the Swift package `Madeleine` at the root of this repository, for iOS 15 or later. In Xcode, add the package by the URL of this repository.

```swift
import Madeleine

// In application(_:didFinishLaunchingWithOptions:), before the first screen appears.
Madeleine.configure(serverURL: URL(string: "https://www.example.com")!)
Madeleine.start(userID: currentUser?.id)

// Measure a custom event. The SDK attaches the name of the screen in front.
Madeleine.track("add_to_cart", params: ["item_id": "A-1001", "price": 2980])

// When the user logs in or out.
Madeleine.setUserID(nil)

// When the app learns or changes an attribute of the user, set it as a user property. Pass nil to clear it.
Madeleine.setUserProperty("plan", "free")
Madeleine.setUserProperty("registered_at", .time(Date()))

// Suppress popups while a payment sheet is open.
Madeleine.startPopupSuppression("checkout_sheet")
Madeleine.endPopupSuppression("checkout_sheet")
```

The screens are UIViewControllers, and the SDK learns that one has come to the front by replacing `viewDidAppear(_:)` of UIViewController. In SwiftUI apps, or if another library also replaces that method, pass `measuresScreenViews: false` to `configure` and call `Madeleine.trackScreenView("Home")` when a screen appears.

#### Android

The Android SDK is the library module `sdk/android/madeleine`, for Android 7.0 (API level 24) or later. It is not published to Maven Central yet, so include the module in your app's Gradle build:

```kotlin
// settings.gradle.kts
include(":madeleine")
project(":madeleine").projectDir = file("../madeleine/sdk/android/madeleine")

// build.gradle.kts of your app module
dependencies {
    implementation(project(":madeleine"))
}
```

The module applies the `com.android.library` plugin without a version, so declare it in the root `build.gradle.kts` with the version of the Android Gradle plugin that your app uses, for example `id("com.android.library") version "9.5.3" apply false`.

```kotlin
import madeleine.Madeleine

// In Application.onCreate, before the first Activity appears.
Madeleine.configure(this, "https://www.example.com")
Madeleine.start(currentUser?.id)

// Measure a custom event. The SDK attaches the name of the screen in front.
Madeleine.track("add_to_cart", mapOf("item_id" to "A-1001", "price" to 2980))

// When the user logs in or out.
Madeleine.setUserId(null)

// When the app learns or changes an attribute of the user, set it as a user property. Pass null to clear it.
Madeleine.setUserProperty("plan", "free")
Madeleine.setUserProperty("registered_at", Date())

// Suppress popups while a payment sheet is open.
Madeleine.startPopupSuppression("checkout_sheet")
Madeleine.endPopupSuppression("checkout_sheet")
```

The screens are Activities. In apps that switch screens within one Activity, pass `measuresScreenViews = false` to `configure` and call `Madeleine.trackScreenView("Home")` when a screen appears. The back operation closes a popup.

## Setting up the operator pages

Prepare a host name only for the operator pages, such as admin.example.com, and set its origin in `OPERATOR_ORIGIN`. Do not use the host of the website, because the scripts on the website could then read the operator pages. Configure a load balancer as follows:

- Forward the requests for the host name to port 8081 of the delivery server, over HTTPS up to the load balancer.
- Keep the Host header unchanged. The delivery server rejects requests to other hosts.
- Send health checks to `/healthz` on port 8080, because health checks usually have another Host header.

Engineers add and stop operators on the host of the delivery server, with `DATABASE_URL` and `OPERATOR_ORIGIN` set as for the delivery server:

```sh
madeleine-server operator add "Hanako Tanaka"
madeleine-server operator reissue-url "Hanako Tanaka"
madeleine-server operator stop "Hanako Tanaka"
```

- `add` adds an operator and prints a URL for registering the first passkey. The URL works once and for 24 hours. Anyone who has it can register a passkey, so send it only to the operator.
- `reissue-url` prints a new URL, for example for an operator who lost every device with a passkey. The previous URL stops working, and the registered passkeys remain.
- `stop` deletes the operator with the passkeys and sessions. The next request of the operator gets the login page. To make the passkey of a lost device unusable, stop the operator and add the operator again.

An operator logs in again 24 hours after the last login. To log in on another device, an operator can add a passkey from the operator pages on that device, or scan the QR code that the browser shows with a phone that has a passkey.

## Setting user properties by user ID

Set the attributes that are decided outside the website and the apps, such as a membership rank that a batch job calculates, by specifying user IDs. The delivery server uses the values for the users who are logged in with those user IDs. When an SDK also sets the same user property, the value set later remains.

The names and the values follow the same rules in the SDKs, in requests and in CSV files:

- A name starts with a letter and has up to 40 letters, digits and underscores. The delivery server accepts up to 25 names.
- A value is a string of up to 100 characters, a number or a time.

By user ID, the user ID also has a limit of 256 characters.

### From your servers

Create an API key and its SHA-256 hash:

```sh
API_KEY=$(openssl rand -hex 32)
echo "API key: $API_KEY"
printf %s "$API_KEY" | openssl dgst -sha256 -r
```

Set the 64 hexadecimal digits of the hash in `API_KEY_HASHES` of the delivery server, and keep the API key on the servers that send the requests. Do not put the API key in the website or the apps, because anyone who has it can change the user properties of every user.

Send the values over HTTPS to `/madeleine/v1/user-properties` under the origin of your website. One request can have up to 1,000 users. A time is an object whose `time` is in the format of RFC 3339 with a UTC offset. `null` clears a value.

```sh
curl https://www.example.com/madeleine/v1/user-properties \
  -H "Authorization: Bearer $API_KEY" \
  -d '{
    "users": [
      {"user_id": "u-1001", "properties": {"rank": "gold", "points": 1200, "registered_at": {"time": "2026-12-01T09:00:00+09:00"}}},
      {"user_id": "u-2002", "properties": {"rank": "silver", "coupon": null}}
    ]
  }'
```

The delivery server returns 204 when it stored all the values. If a part of the request breaks the rules, it stores nothing and returns 400 with the invalid parts:

```json
{"errors":[{"path":"users[1].properties.rank","reason":"the string is longer than 100 characters"}]}
```

To replace an API key, add the hash of the new one to `API_KEY_HASHES`, change the API key on your servers, and then remove the old hash. The delivery server reads `API_KEY_HASHES` when it starts.

### From a CSV file

Open the import page from the operator pages and upload a CSV file in UTF-8 of up to 100 MB. The first row has the names of the columns, and the first column has the user IDs.

```csv
user_id,rank,points
u-1001,gold,1200
u-2002,silver,300
```

A cell with only an integer or a decimal is a number. A time in the format of RFC 3339 with a UTC offset, such as 2026-12-01T09:00:00+09:00, is a time. Any other cell is a string. An empty cell does not change the value. The page shows the number of imported rows, and the lines that were not imported with the reasons.

## Configuration

The delivery server reads its configuration from environment variables. It receives events on port 8080.

| Variable | Description | Default |
| --- | --- | --- |
| `DATABASE_URL` | The PostgreSQL connection URL. Its `pool_max_conns` parameter (for example `?pool_max_conns=10`) sets the maximum number of connections. | |
| `WEBSITE_ORIGIN` | The origin of the website, for example `https://www.example.com`. The delivery server accepts events from the website's SDK only from requests whose Origin header matches it. The apps' SDKs send to another path without this check. The preview of a popup opens button URLs that are paths on this origin. Required. | |
| `OPERATOR_ORIGIN` | The origin of the operator pages, for example `https://admin.example.com`. The `operator` command also reads it. Required. | |
| `OPERATOR_ADDR` | The address on which the delivery server listens for the operator pages. | `:8081` |
| `TZ` | The time zone of the dates and times on the operator pages, for example `Asia/Tokyo`. | The system time zone |
| `API_KEY_HASHES` | The SHA-256 hashes, in hexadecimal and separated by commas, of the API keys with which your servers set user properties by user ID. Without it, the delivery server rejects these requests. | |
| `EXPORT_BUCKET` | The bucket of Amazon S3 or of S3-compatible object storage to which the delivery server exports the events of each finished month as Parquet files, one per day, such as events/year=2027/month=01/day=05.parquet. It exports a month 4 days after the month ends, and drops the month from PostgreSQL 2 months after the month ends. The results page of a popup reads the dropped months from these files, so the delivery server needs permission to write and read them. It reads the region and the credentials in the standard ways of AWS, such as `AWS_REGION` and the IAM role of the task. Without it, the delivery server keeps every month in PostgreSQL. | |
| `EXPORT_ENDPOINT` | The URL of S3-compatible object storage other than Amazon S3. The delivery server then uses path-style URLs and sends checksums only when the storage requires them. | |
| `COUNTRY_DATABASE` | The path of an MMDB file that maps IP addresses to countries, such as MaxMind GeoLite2 Country, IPinfo Lite or DB-IP Lite. Obtain it under the terms of its distributor. The delivery server checks every hour whether the file changed and loads it again, so update it by replacing the file. Without it, popups with countries are shown to no user. | |
| `TRUSTED_PROXIES` | The number of proxies in front of the delivery server, such as 1 for an Application Load Balancer and 2 for CloudFront and an Application Load Balancer. The delivery server takes the user's IP address at this position from the right of X-Forwarded-For. With 0, it uses the address that connected to it. | `0` |
| `READ_TIMEOUT`, `WRITE_TIMEOUT` | The timeouts for reading a request and writing a response. They do not limit the requests of operators who have logged in, because uploading a large CSV file can take longer. | `10s` |
| `IDLE_TIMEOUT` | The time before an idle connection is closed. Make it longer than the idle timeout of the load balancer in front of the delivery server. | `75s` |
| `LOG_LEVEL` | `DEBUG`, `INFO`, `WARN` or `ERROR`. With `DEBUG`, the delivery server logs the time it took to handle each event request. | `INFO` |

The delivery server applies its database migrations at startup.

## Repository layout

```
madeleine/
├── cmd/madeleine-server/  The delivery server's main package
├── internal/              The packages that implement the delivery server
│   └── gen/               Go code generated from proto/
├── proto/                 The messages between the SDK and the delivery server (Protocol Buffers)
├── sdk/web/               The SDK for websites (TypeScript)
│   └── demo/              A Vite demo site that runs the SDK against a local delivery server
├── sdk/ios/               The SDK for iOS apps (Swift)
│   └── demo/              An Xcode app that uses the local Swift package
├── sdk/android/           The SDK for Android apps (Kotlin)
│   ├── madeleine/         The SDK library module
│   └── demo/              An app that uses the local SDK module
├── Package.swift          The Swift package of the iOS SDK
├── docs/                  Design documents
└── compose.yaml           PostgreSQL for development
```

## Design documents

The design documents in `docs/` record the requirements and the design decisions. Read them in this order:

1. [Web engagement work and its problems](docs/01-problems.md)
2. [Web engagement tools](docs/02-web-engagement-tools.md)
3. [The proposed product](docs/03-product.md)
4. Event measurement
   - [PRD: Collecting events](docs/event-measurement/prd-collection.md), [DD: Collecting events](docs/event-measurement/dd-collection.md)
   - [PRD: Recording events](docs/event-measurement/prd-recording.md), [DD: Recording events](docs/event-measurement/dd-recording.md)
   - [PRD: Retaining and viewing events](docs/event-measurement/prd-retention-and-reference.md), [DD: Retaining and viewing events](docs/event-measurement/dd-retention-and-reference.md)
   - [PRD: Protecting event intake](docs/event-measurement/prd-protection.md), [DD: Protecting event intake](docs/event-measurement/dd-protection.md)
   - [Runbook: Checking the visitor ID cookie in Safari](docs/event-measurement/runbook-safari-cookie.md)
5. Operator pages
   - [PRD: Operator pages](docs/operator-pages/prd-operator-pages.md), [DD: Operator pages](docs/operator-pages/dd-operator-pages.md)
6. Live view
   - [PRD: Live view](docs/live-view/prd-live-view.md), [DD: Live view](docs/live-view/dd-live-view.md)
7. Popups
   - [PRD: Registering popups](docs/popup/prd-registration.md), [DD: Registering popups](docs/popup/dd-registration.md)
   - [PRD: Displaying popups](docs/popup/prd-display.md), [DD: Displaying popups](docs/popup/dd-display.md)
8. Delivery conditions
   - [PRD: In-session delivery conditions](docs/delivery-conditions/prd-in-session.md), [DD: In-session delivery conditions](docs/delivery-conditions/dd-in-session.md)
   - [PRD: Cross-session delivery conditions](docs/delivery-conditions/prd-cross-session.md), [DD: Cross-session delivery conditions](docs/delivery-conditions/dd-cross-session.md)
   - [PRD: Behavior conditions on event parameter values](docs/delivery-conditions/prd-event-parameters.md), [DD: Behavior conditions on event parameter values](docs/delivery-conditions/dd-event-parameters.md)
9. Linking user IDs
   - [PRD: Linking user IDs](docs/user-id/prd-user-id.md), [DD: Linking user IDs](docs/user-id/dd-user-id.md)
10. Mobile SDK
    - [PRD: Measuring app events](docs/mobile-sdk/prd-app-events.md), [DD: Measuring app events](docs/mobile-sdk/dd-app-events.md)
    - [PRD: Showing popups in apps](docs/mobile-sdk/prd-app-popups.md), [DD: Showing popups in apps](docs/mobile-sdk/dd-app-popups.md)
11. Measuring effectiveness
    - [PRD: Control groups](docs/effect-measurement/prd-control-group.md), [DD: Control groups](docs/effect-measurement/dd-control-group.md)
    - [PRD: Comparing effectiveness](docs/effect-measurement/prd-comparison.md), [DD: Comparing effectiveness](docs/effect-measurement/dd-comparison.md)
    - [PRD: Judging effectiveness](docs/effect-measurement/prd-judgment.md), [DD: Judging effectiveness](docs/effect-measurement/dd-judgment.md)
12. Showing popups again, priority, and suppression
    - [PRD: Showing popups again](docs/popup/prd-redisplay.md), [DD: Showing popups again](docs/popup/dd-redisplay.md)
    - [PRD: Popup priority](docs/popup/prd-priority.md), [DD: Popup priority](docs/popup/dd-priority.md)
    - [PRD: Suppressing popup display](docs/popup/prd-suppression.md), [DD: Suppressing popup display](docs/popup/dd-suppression.md)
13. Delivery conditions on user attributes
    - [PRD: Delivery conditions on first-use time](docs/user-attributes/prd-first-use.md), [DD: Delivery conditions on first-use time](docs/user-attributes/dd-first-use.md)
    - [PRD: Delivery conditions on language and app version](docs/user-attributes/prd-language-and-version.md), [DD: Delivery conditions on language and app version](docs/user-attributes/dd-language-and-version.md)
    - [PRD: Delivery conditions on user properties](docs/user-attributes/prd-user-properties.md), [DD: Delivery conditions on user properties](docs/user-attributes/dd-user-properties.md)
    - [PRD: Delivery conditions on country](docs/user-attributes/prd-country.md), [DD: Delivery conditions on country](docs/user-attributes/dd-country.md)
    - [PRD: Setting user properties by user ID](docs/user-attributes/prd-user-properties-by-user-id.md), [DD: Setting user properties by user ID](docs/user-attributes/dd-user-properties-by-user-id.md)

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for how to build, test and propose changes.

## License

Madeleine is licensed under the [Apache License 2.0](LICENSE).

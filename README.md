<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.svg">
  <img src="docs/images/logo.svg" alt="The logo of Madeleine: a madeleine with a bite taken out of it" width="96">
</picture>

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

Marketers register the popup on the operator pages, without a release:

![A marketer enters a coupon popup, changes its button from yellow to red, chooses the audience, and registers it](docs/images/register.gif)

The name comes from the madeleine in Proust's *In Search of Lost Time*. A taste of a madeleine brings back the narrator's past. In the same way, one action of a user triggers an engagement based on the behavior that the user has built up.

## Features

- **Event measurement.** The SDKs measure page views on the website, screen views in the apps, and custom events, and send them to the delivery server. The delivery server records each event in PostgreSQL once, even when an SDK sends it again.
- **Operator pages with passkeys.** Marketers and engineers open the operator pages in the browsers of their own devices and log in with passkeys, so there are no passwords to guess or to enter on a fake login page.
- **Popups without a release.** Marketers register popups on the operator pages: a headline, a body, an image and a button, with the delivery period and the places to show them on: pages of the website and screens of the iOS and Android apps. Before registering a popup, they check in a preview how it looks on a computer and on a smartphone, and where its button leads.
- **Showing again and priority.** Marketers choose whether a user sees a popup only once, or again a set number of days after the last display. When several popups match on one page, the delivery server chooses the one with the highest priority.
- **Display suppression.** The website and the apps can suppress popups through the SDKs where popups should not appear, such as while a payment sheet is open.
- **Audiences.** Marketers choose the users who see a popup by their behavior, first-use time, language, country, app version and user properties. Some conditions can be required of every user, and others can be put in "or" groups, of which a user needs to match one. The operator pages describe the audience in a sentence.
- **Behavior conditions.** A condition can require that a user caused an event or viewed a page a given number of times, in this session or in the past 1 to 30 days. An event condition can also require values of the event's parameters, such as a category or a price range.
- **Linking user IDs.** When the website or an app passes the ID of a logged-in member, the delivery server counts that member's behavior across browsers, apps and devices.
- **User properties.** A condition can require values of attributes of users, such as a plan, a membership rank or the time of registration. The website and the apps set them through the SDKs, your servers set them by user ID, and marketers import them from CSV files.
- **Live view.** The operator pages show the active users, the pages they are on, and the events of the past 30 minutes.
- **Control groups and conversion rates.** Before delivering a popup to every user, marketers can compare its effect on 1% to 50% of the users who match its delivery conditions with a control group of the same size. Each user takes part in only one comparison at a time. The results page compares the conversion rates of the two groups and, after the delivery period and the conversion window have passed, shows whether the popup raised or lowered the conversion rate. It also tells when the sizes of the two groups differ by more than chance is likely to explain.

## Adding Madeleine to your system

You add three things to the system that you already have: the delivery server with PostgreSQL, two rules on your load balancer, and the SDKs in your website and apps.

![The load balancer forwards www.example.com/madeleine/ and admin.example.com to the delivery server, and the other paths of the website to the website's servers as before](docs/images/system.svg)

The browser and the apps send events to `/madeleine/` on the origin of your website, and the delivery server returns the popups to show in its responses. Your website's servers do not call the delivery server to show popups.

Take these steps to show the first popup on your website:

1. **Engineers who run servers** prepare PostgreSQL, and [start the delivery server](docs/running-the-delivery-server.md) with the origins of your website and of the operator pages.
2. They add the two rules in the figure to the load balancer: [`/madeleine/` on the website](docs/running-the-delivery-server.md#forwarding-the-requests-of-the-sdks) and [a host name for the operator pages](docs/running-the-delivery-server.md#setting-up-the-operator-pages).
3. They add operators with the `operator add` command. Each operator opens the printed URL and registers a passkey.
4. **Engineers of the website** add [the web SDK](sdk/web/README.md), call `init` on every page, and release the website. For apps, engineers add [the iOS SDK](sdk/ios/README.md) or [the Android SDK](sdk/android/README.md). The web SDK is not on the npm registry yet, and the Android SDK is not on Maven Central yet, so engineers add them from a clone of this repository.
5. They open the website, and check on the operator pages that the page views arrive.
6. **Marketers** register a popup on the operator pages. It appears on the website from the start of its delivery period, without another release.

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

1. Open http://localhost:8081/popups/new and enter a headline, a button label, and a button URL such as `/coupon`. Set the target page path to `/items/` with prefix match, and set a delivery period that includes the current time. In the shared conditions of the audience, press "Add a condition" and choose "Number of events". Enter `add_to_cart` as the event name, choose "At least", and enter `1` as the times. Then press "Register".
2. Open http://localhost:5173/items/123 and click "Add to cart". The popup appears.

To see the recorded events, open http://localhost:8081/visitors, and choose a visitor ID. The live view is at http://localhost:8081/live.

## Documentation

| What you want to do | Document |
| --- | --- |
| Add the SDK to your website or app | SDK for [websites](sdk/web/README.md), [iOS](sdk/ios/README.md) or [Android](sdk/android/README.md) |
| Run the delivery server and add operators | [Running the delivery server](docs/running-the-delivery-server.md) |
| Set user properties from your servers or a CSV file | [Setting user properties by user ID](docs/setting-user-properties.md) |
| Learn why Madeleine works as it does | [Design documents](docs/design-documents.md) |
| Build, test and change Madeleine | [Contributing to Madeleine](CONTRIBUTING.md) |

## License

Madeleine is licensed under the [Apache License 2.0](LICENSE).

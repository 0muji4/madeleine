# PRD: Delivery conditions on language and app version

## Background

A popup helps the user who sees it when the user can read its text and use the destination of its button. A popup written in Japanese does not get its meaning across to users who do not read Japanese. If a popup that announces a new feature of the app is shown in an old version of the app that does not include that feature, the destination screen does not open when the user presses the button. Conversely, the marketer sometimes wants to show a popup that encourages an update only to users of old versions. Firebase Remote Config also has the device language and the app version as conditions for targeting ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). However, the delivery conditions of this product are currently only the target page or screen, the delivery period, behavior conditions, and the first-use time, and the marketer cannot target popups by language or app version. To target popups by app version, an engineer needs to write the check in the code of the app and release a version that includes the check. Furthermore, that check does not apply to popups that the marketer registers after the release. To solve this problem, the product adds the language and the app version to the delivery conditions.

## Approach

The SDKs of the website and the app send the language of the browser or the device to the delivery server together with events. The SDK of the app also sends the app version. The marketer adds conditions on the language and on the app version to the audience of a popup (Table 1, Table 2).

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration of conditions on the language in the audience.

The language is the language that the user set on the browser or the device, and is expressed as a language tag such as ja or en-US. Firebase Remote Config also expresses the device language as a language tag such as es-ES or en-US, and matches users whose language matches any in a list ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). A language that the marketer registers without a region matches all regions of the same language. For example, en matches both en-US and en-GB, and en-US matches only en-US. For a popup whose text does not change by region, the marketer only needs to register the language without listing regions. This way of matching a language range to a language tag is the same as the basic filtering of RFC 4647 ([RFC 4647](https://www.rfc-editor.org/rfc/rfc4647)). A popup without a condition on the language matches users of all languages.

There are two comparisons: "is one of" and "is none of" a list. For example, to show an English guide to users who do not read Japanese, the marketer registers "is none of" with a list that holds only ja, and does not have to list every language other than Japanese. The language of a user from whose browser or device no language was received is "no value". A list can also hold "no value", so the marketer can choose whether to include or exclude users whose language is unknown.

#### R2 The delivery server accepts the registration of conditions on the app version in the audience.

There are three comparisons: "at or above" a version, "before" a version, and "has no value". For a guide to a new feature, the marketer specifies the first version that includes the feature with "at or above", and for a guide to an update, the marketer specifies the latest version with "before". The delivery server compares versions of numbers separated by dots, such as 3.10.0, as numbers part by part. This is because comparing them as strings would judge 3.10.0 to be earlier than 3.9.0. Firebase Remote Config also compares versions that consist only of numbers by their magnitude ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)).

The website has no app version, so the version of a user on the website is "no value". "At or above" and "before" match only users of the app, and "has no value" matches only users of the website. To show a guide both in apps of version 3.2.0 or later and on the website, the marketer puts "at or above 3.2.0" in the first group and "has no value" in the second group. When the version numbers differ between iOS and Android, the marketer registers separate popups per platform.

Table 1 shows an example of registering a popup that guides Japanese users to the recipe saving feature added to the app. The template fields are omitted. Assume that the saving feature was added in version 3.2.0.

| Setting | Value |
| --- | --- |
| Target screen | home |
| Platforms | iOS, Android |
| Delivery period | 2027-01-01 00:00 to 2027-01-31 23:59 |
| Shared conditions (row 1) | Language is one of the list (ja) |
| Shared conditions (row 2) | App version is at or above 3.2.0 |

Table 2 shows an example in which three users open the home screen of the app during the delivery period of the popup in Table 1.

| Visitor ID | Language | App version | Popup |
| --- | --- | --- | --- |
| v-7f3a | ja-JP | 3.2.1 | Shown |
| v-2c9d | ja-JP | 3.1.4 | Not shown (a version without the saving feature) |
| v-91be | en-US | 3.2.1 | Not shown (not Japanese) |

## Out of scope

- Targeting popups by a language setting that the website or the app has of its own
- Comparing versions that include characters other than numbers, such as 3.2.0-beta, by magnitude

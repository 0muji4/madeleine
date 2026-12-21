# PRD: Delivery conditions on language and app version

## Background

A popup helps the user who sees it when the user can read its text and use the destination of its button. A popup written in Japanese does not get its meaning across to users who do not read Japanese. If a popup that announces a new feature of the app is shown in an old version of the app that does not include that feature, the destination screen does not open when the user presses the button. Conversely, the marketer sometimes wants to show a popup that encourages an update only to users of old versions. Firebase Remote Config also has the device language and the app version as conditions for targeting ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). However, the delivery conditions of this product are currently only the target page or screen, the delivery period, behavior conditions, and the first-use time, and the marketer cannot target popups by language or app version. To target popups by app version, an engineer needs to write the check in the code of the app and release a version that includes the check. Furthermore, that check does not apply to popups that the marketer registers after the release. To solve this problem, the product adds the language and the app version to the delivery conditions.

## Approach

The SDKs of the website and the app send the language of the browser or the device to the delivery server together with events. The SDK of the app also sends the app version. The marketer adds the languages to show and the range of app versions to show to the delivery conditions of a popup (Table 1, Table 2).

## Requirements

### Functional requirements

#### R1 The delivery server accepts, for each popup, the registration of a list of languages to show.

The language is the language that the user set on the browser or the device, and is expressed as a language tag such as ja or en-US. Firebase Remote Config also expresses the device language as a language tag such as es-ES or en-US, and matches users whose language matches any in a list ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). A language that the marketer registers without a region matches all regions of the same language. For example, en matches both en-US and en-GB, and en-US matches only en-US. For a popup whose text does not change by region, the marketer only needs to register the language without listing regions. This way of matching a language range to a language tag is the same as the basic filtering of RFC 4647 ([RFC 4647](https://www.rfc-editor.org/rfc/rfc4647)). A popup without a list of languages matches users of all languages.

#### R2 The delivery server accepts, for each popup, the registration of a range of app versions to show.

The marketer specifies the range by its lower version, its upper version, or both. The lower version matches apps of that version or later. The upper version matches apps of versions before it. For a guide to a new feature, the marketer specifies the first version that includes the feature as the lower version, and for a guide to an update, the marketer specifies the latest version as the upper version. The delivery server compares versions of numbers separated by dots, such as 3.10.0, as numbers part by part. This is because comparing them as strings would judge 3.10.0 to be earlier than 3.9.0. Firebase Remote Config also compares versions that consist only of numbers by their magnitude ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)).

The range of versions applies only to app events. The website has no app version, so the range of versions does not change what the website shows. When the version numbers differ between iOS and Android, the marketer registers separate popups per platform.

Table 1 shows an example of registering a popup that guides Japanese users to the recipe saving feature added to the app. The template fields are omitted. Assume that the saving feature was added in version 3.2.0.

| Setting | Value |
| --- | --- |
| Target screen | home |
| Platforms | iOS, Android |
| Delivery period | 2027-01-01 00:00 to 2027-01-31 23:59 |
| Language | ja |
| App version | 3.2.0 or later |

Table 2 shows an example in which three users open the home screen of the app during the delivery period of the popup in Table 1.

| Visitor ID | Language | App version | Popup |
| --- | --- | --- | --- |
| v-7f3a | ja-JP | 3.2.1 | Shown |
| v-2c9d | ja-JP | 3.1.4 | Not shown (a version without the saving feature) |
| v-91be | en-US | 3.2.1 | Not shown (not Japanese) |

## Out of scope

- Targeting popups by a language setting that the website or the app has of its own
- Comparing versions that include characters other than numbers, such as 3.2.0-beta, by magnitude

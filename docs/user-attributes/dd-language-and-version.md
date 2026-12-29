# DD: Delivery conditions on language and app version

## Background

PRD: Delivery conditions on language and app version requires the delivery server to accept the registration of conditions on the language (R1) and on the app version (R2) in the audience. The language is the language that the user set on the browser or the device, and a language registered without a region matches all regions of the same language. The delivery server compares versions of numbers separated by dots as numbers part by part. The language of a user from whom no language was received, and the version of a user on the website, are "no value".

The current delivery server receives the platform of a request and the page or screen where an event occurred, but does not receive the user's language or the app version. The question this DD answers is how the SDKs should tell the delivery server the language and the version, and how the delivery server should compare them, so that it can decide the popup to show by the two conditions.

## Overview

The SDKs and the delivery server check the conditions on language and version in the following order.

1. On the popup registration page, the marketer adds rows with conditions on the language and on the app version to the audience.
2. The SDK includes one language, the one that the user prefers most, in the request that sends events (Q2). The SDK of the app also includes the app version. The SDK sends both per request, not per event (Q1).
3. When the delivery server decides which popup to show, it compares the language and the version of the request with the rows in the audience of each popup.

In this design, the following two points involve a trade-off between alternatives and require a decision.

- How to send the language and the version (Q1, R1, R2): The delivery server does not record the language and the version per event. In exchange, the recorded events do not grow.
- Which language to send (Q2, R1): Of popups registered separately per language, only the one in the language that the user prefers most matches. In exchange, a popup registered only in the user's second or later language is not shown to that user.

## Q1 How to send the language and the version

Under R1 and R2, the delivery server must know the user's language and app version when it decides which popup to show. In the response to the request that delivered the events, the delivery server returns the popups that it decided with the events of that request as triggers. The browser or the app that sent that request shows those popups.

### Chosen design: Send them per request

The SDK puts the language and the app version at the time it sends the request into new fields of CollectRequest. As with the platform, the delivery server uses these values in the decisions triggered by all events of the request. The browser or the app that sent the request shows the popup, so checking with the values at the time of sending the request matches the language and the version at the time of display. The delivery server does not record the language and the version in the events table.

### Rejected alternative: Send them per event and record them with the events

Another option is for the SDK to attach the language and the version at the time of occurrence to each event, and for the delivery server to record them as columns of the events. With this method, the recorded events can later be aggregated by language or version.

However, what R1 and R2 require is the check with the language and the version at the time of display, and they do not use the language or the version of past events. On the other hand, the language ja-JP and the version 3.2.1 are about 5 bytes each, and every event grows by that much. At 30 million events a day, the example in PRD: Retaining and viewing events, the delivery server would record about 0.3 GB more a day. To keep values that the check does not use out of recording, which happens frequently, we choose the chosen design.

## Q2 Which language to send

Under R1, the delivery server checks whether the user's language matches any in the registered list of languages. A browser or a device can hold several languages in the order the user prefers. For example, the browser of a user who prefers English most and can also read Japanese holds en-US and ja. On the other hand, the marketer of a multilingual service registers popups with the same content separately per language.

### Chosen design: Send only the one language that the user prefers most

The SDK sends only the one language that the user prefers most. In a service that registers English and Japanese popups separately, only the English popup matches the user above. Therefore, the user sees the popup in the language they read best.

With this method, when no English popup is registered and only a Japanese popup exists, the Japanese popup is not shown to the user above either.

### Rejected alternative: Send all preferred languages and match if any of them matches

Another option is for the SDK to send all languages that the user prefers, and for the delivery server to match popups whose list matches any of them. Firebase Remote Config also matches a condition if any of the app's languages matches a language in the list ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). With this method, a popup registered only in the second or later language is also shown to that user.

However, with this method, both the English and the Japanese popups match the user above. The delivery server selects the one with the newest registration time among the matching popups, so if the Japanese popup is registered later, the Japanese popup is shown even to users who prefer English most. The marketer would control which of the popups registered separately per language is shown by the order of registration. Therefore, we choose the chosen design, in which each popup registered per language matches only the users of that one language.

## Detailed design

### Request format

The SDK sends the language and the app version in CollectRequest. The SDK of the website sends the app version empty.

```proto
message CollectRequest {
  // Fields 1 to 4, from sent_at_ms to platform, do not change
  string language = 5;     // Language tag of the language the user prefers most (e.g. ja-JP)
  string app_version = 6;  // App version (apps only)
}
```

### Values that the SDKs send

The SDK of the website sends navigator.language as the language. navigator.language represents the language that the user prefers, which is usually the language of the browser's UI ([MDN](https://developer.mozilla.org/en-US/docs/Web/API/Navigator/language)). The SDK of iOS sends the first element of Locale.preferredLanguages, and the SDK of Android sends the language tag of the first element of LocaleList.getDefault(), as the language. For the app version, the SDK of iOS sends CFBundleShortVersionString and the SDK of Android sends versionName. Firebase Remote Config also uses these two values as the app version ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)).

### Matching languages

Language tags are case-insensitive ([RFC 5646](https://www.rfc-editor.org/rfc/rfc5646)), so the delivery server lowercases both before comparing. The delivery server matches when the registered language is the same as the language of the request, or when the language of the request starts with "the registered language + hyphen". For example, a registered ja matches ja and ja-JP, and does not match jav. If the language of the request is empty, the delivery server treats the language as "no value", which matches only when the list includes "no value". A row with "is one of" is met when at least one entry of the list matches, and a row with "is none of" is met when no entry matches.

### Comparing versions

The delivery server splits a version by dots and treats it as an array of the parts as integers. It removes trailing zeros, so 3.2 and 3.2.0 are the same version. The delivery server turns both the version in the condition and the version of the request into these arrays, and compares them element by element. If one is the same as the start of the other, the shorter one is smaller. Therefore, 3.10 is greater than 3.9, and 3.2 is less than 3.2.1.

When the version of the request includes characters other than numbers and dots, such as 3.2.0-beta, the delivery server cannot turn it into an array. In this case, none of the rows "at or above", "before" and "has no value" is met. This keeps an app that may or may not include the features of a given version from being shown a guide to features from that version onward. For requests from the website, the delivery server treats the version as "no value": rows with "at or above" and "before" are not met, and only rows with "has no value" are met. The delivery server does not skip the rows on the version for the website, because every user of the website would then match an "or" group that has only rows on the version.

### Registration page

In the input fields of the audience, the delivery server lets the marketer also choose the language and the app version as the kind of a row. In a row on the language, the marketer chooses "is one of" or "is none of", and enters languages separated by commas. To include "no value" in the list, the marketer checks the checkbox next to the list. In a row on the version, the marketer chooses "at or above", "before", or "has no value", and enters a version except for "has no value". The delivery server checks that each language consists of letters and digits joined by hyphens, and that each version consists of numbers separated by dots. When one group or the shared conditions have both an "at or above" row and a "before" row, the delivery server also checks that there is a version that meets both.

## Out of scope

- Aggregating the recorded events by language or app version

## References

- Firebase, "[Remote Config conditional expression reference](https://firebase.google.com/docs/remote-config/condition-reference)", Firebase Documentation
- MDN, "[Navigator: language property](https://developer.mozilla.org/en-US/docs/Web/API/Navigator/language)"
- IETF, "[RFC 5646: Tags for Identifying Languages](https://www.rfc-editor.org/rfc/rfc5646)"

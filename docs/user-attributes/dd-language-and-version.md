# DD: Delivery conditions on language and app version

## Background

PRD: Delivery conditions on language and app version requires the delivery server to accept, for each popup, the registration of a list of languages to show (R1) and a range of app versions to show (R2). The language is the language that the user set on the browser or the device, and a language registered without a region matches all regions of the same language. The delivery server compares versions of numbers separated by dots as numbers part by part, and applies the range only to app events.

The current delivery server receives the platform of a request and the page or screen where an event occurred, but does not receive the user's language or the app version. The question this DD answers is how the SDKs should tell the delivery server the language and the version, and how the delivery server should compare them, so that it can decide the popup to show by the two conditions.

## Overview

The SDKs and the delivery server check the conditions on language and version in the following order.

1. On the popup registration page, the marketer enters the list of languages to show and the lower and upper app versions. Any of them can be empty.
2. The SDK includes one language, the one that the user prefers most, in the request that sends events (Q2). The SDK of the app also includes the app version. The SDK sends both per request, not per event (Q1).
3. In the query that decides which popup to show, the delivery server takes as candidates only the popups whose list of languages matches the language of the request and whose range of versions contains the version of the request.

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

Language tags are case-insensitive ([RFC 5646](https://www.rfc-editor.org/rfc/rfc5646)), so the delivery server lowercases both before comparing. The delivery server matches when the registered language is the same as the language of the request, or when the language of the request starts with "the registered language + hyphen". For example, a registered ja matches ja and ja-JP, and does not match jav. If the language of the request is empty, popups with a list of languages do not match.

### Comparing versions

The delivery server splits a version by dots and treats it as an array of the parts as integers. It removes trailing zeros, so 3.2 and 3.2.0 are the same version. The delivery server stores the registered lower and upper versions as these arrays, turns the version of the request into the same array, and compares them in the query. PostgreSQL compares arrays element by element, and if one is the same as the start of the other, the shorter one is smaller. Therefore, 3.10 is greater than 3.9, and 3.2 is less than 3.2.1.

When the version of the request includes characters other than numbers and dots, such as 3.2.0-beta, the delivery server cannot turn it into an array. In this case, popups with a range of versions do not match. This keeps an app that may or may not include the features of a given version from being shown a guide to features from that version onward. Popups without a range match regardless of the version. For requests from the website, the delivery server does not check the range of versions.

### Registration page

The delivery server adds input fields for the list of languages and the lower and upper versions to the popup registration and edit pages. The marketer enters languages separated by commas. The delivery server checks that each language consists of letters and digits joined by hyphens, that each version consists of numbers separated by dots, and, when both the lower and the upper versions are given, that the lower is less than the upper. Popups registered before this feature have neither a list of languages nor a range of versions.

## Out of scope

- Aggregating the recorded events by language or app version

## References

- Firebase, "[Remote Config conditional expression reference](https://firebase.google.com/docs/remote-config/condition-reference)", Firebase Documentation
- MDN, "[Navigator: language property](https://developer.mozilla.org/en-US/docs/Web/API/Navigator/language)"
- IETF, "[RFC 5646: Tags for Identifying Languages](https://www.rfc-editor.org/rfc/rfc5646)"

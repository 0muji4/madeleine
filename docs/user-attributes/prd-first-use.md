# PRD: Delivery conditions on first-use time

## Background

The popups that the marketer wants to show differ between users who have just started using the service and users who have used it for a long time. The marketer wants to show users who have just started a guide to using the service or a first-time coupon, and to show long-time users an announcement of a new feature or a thank-you gift. Firebase Remote Config also has a condition that targets users by the time they first opened the app, and lists onboarding for new users and gifts for users who started in a certain period as its uses ([Firebase](https://firebase.google.com/docs/remote-config/use-cases/first-time-app-use)). However, the delivery conditions of this product are currently only the target page, the delivery period, and behavior conditions, and the marketer cannot target popups by when users started using the service. Behavior conditions count events of at most the past 30 days, so they cannot tell whether a user has been using the service since before 30 days ago. To target popups this way in Google Tag Manager (GTM), someone must write JavaScript in a Custom HTML tag that stores the time of the first visit in a cookie. Furthermore, Safari limits the lifetime of cookies set by JavaScript to a maximum of 7 days ([ITmedia Alternative Blog](https://blogs.itmedia.co.jp/agile/2025/06/GTM100DAY_DAY88.html)). Therefore, a Safari user who has not visited for 8 days or more is treated as a user who has just started when they visit again. To solve this problem, the product adds the first-use time to the delivery conditions.

## Approach

The delivery server of this product records each user's events with a visitor ID. Therefore, when the delivery server records a user's event for the first time, it keeps the occurrence time of that event as the user's first-use time. The marketer only adds a range of first-use times to the delivery conditions of a popup, and can target popups by when users started using the service without writing code (Table 1, Table 2).

## New concepts

### First-use time

The first-use time is the time when a user started using the website or the app, and is the occurrence time of the earliest event among the events of that user that the delivery server recorded. Google Analytics also logs first\_visit when a user first visits a website and first\_open when a user first launches an app ([Google Analytics Help](https://support.google.com/analytics/answer/9234069)).

For users who used the website or the app before it embedded this product, the first-use time is the time when they first sent an event after the product was embedded. This is because the delivery server has not received the events from before the product was embedded. first\_open of Google Analytics is also logged only by versions of the app that include the Firebase SDK ([Google Analytics Help](https://support.google.com/analytics/answer/9234069)).

## Requirements

### Functional requirements

#### R1 The delivery server accepts, for each popup, the registration of a range of first-use times.

The marketer specifies the range by its start time, its end time, or both. If the marketer specifies only the start, users who started at or after that time match. If the marketer specifies only the end, users who started before that time match. If the marketer specifies both, users who started between them match. The first-open condition of Firebase Remote Config is also specified as before or at-or-after a time, and a range is made by combining two of them ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). For example, to show a guide to a new feature launched in January only to users who started in January or later, the marketer specifies 2027-01-01 00:00 as the start. To show a thank-you gift to users who have used the service for 3 months or more, the marketer specifies the time 3 months ago as the end.

Table 1 shows an example of registering a popup that shows a guide to using the service to users who have just started. The template fields are omitted.

| Setting | Value |
| --- | --- |
| Target page | Pages whose path starts with / (prefix match) |
| Delivery period | 2027-01-01 00:00 to 2027-01-31 23:59 |
| First-use time | At or after 2027-01-01 00:00 |

Table 2 shows an example in which three users open a page at 2027-01-10 10:00, during the delivery period of the popup in Table 1.

| Visitor ID | First-use time | Popup |
| --- | --- | --- |
| v-7f3a | 2027-01-08 21:30 | Shown |
| v-2c9d | 2026-06-15 12:00 | Not shown |
| v-91be | 2027-01-10 10:00 | Shown |

v-91be is a user who visits for the first time with this page view. The delivery server keeps the first-use time when it records this page view, so it can show the popup even on the first page the user visits.

### Non-functional requirements

#### N1 The delivery server keeps first-use times with no time limit.

In conditions that target long-time users, the first-use time is months or years ago. The delivery server shows only events within 2 months of their occurrence in the list of events and the events of one user (PRD: Retaining and viewing events). However, first-use times older than that must still be usable in delivery conditions.

## Out of scope

- Conditions specified as a number of days from the time of the check, such as within N days of first use
- Including use from before the product was embedded in the first-use time

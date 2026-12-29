# PRD: Delivery conditions on first-use time

## Background

The popups that the marketer wants to show differ between users who have just started using the service and users who have used it for a long time. The marketer wants to show users who have just started a guide to using the service or a first-time coupon, and to show long-time users an announcement of a new feature or a thank-you gift. Firebase Remote Config also has a condition that targets users by the time they first opened the app, and lists onboarding for new users and gifts for users who started in a certain period as its uses ([Firebase](https://firebase.google.com/docs/remote-config/use-cases/first-time-app-use)). However, the delivery conditions of this product are currently only the target page, the delivery period, and behavior conditions, and the marketer cannot target popups by when users started using the service. Behavior conditions count events of at most the past 30 days, so they cannot tell whether a user has been using the service since before 30 days ago. To target popups this way in Google Tag Manager (GTM), someone must write JavaScript in a Custom HTML tag that stores the time of the first visit in a cookie. Furthermore, Safari limits the lifetime of cookies set by JavaScript to a maximum of 7 days ([ITmedia Alternative Blog](https://blogs.itmedia.co.jp/agile/2025/06/GTM100DAY_DAY88.html)). Therefore, a Safari user who has not visited for 8 days or more is treated as a user who has just started when they visit again. To solve this problem, the product adds the first-use time to the delivery conditions.

## Approach

The delivery server of this product records each user's events with a visitor ID. Therefore, when the delivery server records a user's event for the first time, it keeps the occurrence time of that event as the user's first-use time. The marketer only adds conditions on the first-use time to the audience of a popup, and can target popups by when users started using the service without writing code (Table 1, Table 2).

## New concepts

### First-use time

The first-use time is the time when a user started using the website or the app, and is the occurrence time of the earliest event among the events of that user that the delivery server recorded. Google Analytics also logs first\_visit when a user first visits a website and first\_open when a user first launches an app ([Google Analytics Help](https://support.google.com/analytics/answer/9234069)).

For users who used the website or the app before it embedded this product, the first-use time is the time when they first sent an event after the product was embedded. This is because the delivery server has not received the events from before the product was embedded. first\_open of Google Analytics is also logged only by versions of the app that include the Firebase SDK ([Google Analytics Help](https://support.google.com/analytics/answer/9234069)).

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration of conditions on the first-use time in the audience.

The marketer puts a condition on the first-use time in the shared conditions or in an "or" group as one row, in the same way as a behavior condition. There are comparisons with a fixed time and comparisons by the number of days since the user started.

To compare with a fixed time, the marketer chooses "at or after" or "before". For example, to show a guide to a new feature launched in January only to users who started in January or later, the marketer specifies "at or after 2027-01-01 00:00". With two rows, the marketer can specify users who started in a certain period. The first-open condition of Firebase Remote Config is also specified as before or at-or-after a time, and a range is made by combining two of them ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)).

However, if the marketer specified a coupon "only for users within 2 weeks of starting" with a fixed time, the marketer would have to rewrite the condition every day, because the boundary moves every day. Therefore, to compare by the number of days, the marketer chooses "N days or more since" or "less than N days since". The marketer specifies "less than 14 days since" for this coupon, and "90 days or more since" for a thank-you gift to users who have used the service for about 3 months. The delivery server counts the time from the first-use time to the time of the check, with 24 hours as one day. N is an integer of 1 or more. The delivery server keeps first-use times with no time limit (N1), so N has no upper limit. In-app messages of Firebase A/B Testing can also specify the first-open condition as a number of days ([Firebase](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging)).

Table 1 shows an example of registering a popup that shows a guide to using the service to users who have just started. The template fields are omitted.

| Setting | Value |
| --- | --- |
| Target page | Pages whose path starts with / (prefix match) |
| Delivery period | 2027-01-01 00:00 to 2027-01-31 23:59 |
| Shared conditions | Less than 14 days since the first-use time |

Table 2 shows an example in which three users open a page at 2027-01-10 10:00, during the delivery period of the popup in Table 1.

| Visitor ID | First-use time | Popup |
| --- | --- | --- |
| v-7f3a | 2027-01-08 21:30 | Shown |
| v-2c9d | 2026-06-15 12:00 | Not shown |
| v-91be | 2027-01-10 10:00 | Shown |

v-91be is a user who visits for the first time with this page view. The delivery server keeps the first-use time when it records this page view, so it can show the popup even on the first page the user visits.

#### R2 The website and the app show the popup at the moment the user matches, when the user was chosen by behavior conditions.

With conditions on the first-use time, one popup can have both a group with behavior conditions and a group without them. For example, when the marketer puts "less than 14 days since the first-use time" in the first group and "add\_to\_cart at least 1 time in this session" in the second group, the popup is shown to users who have just started and to users who added a product to the cart. A behavior condition captures the moment when the user showed interest or hesitation, so the popup is shown immediately. The first-use time is already known before the user opens the page, so there is no reason to show the popup immediately.

Therefore, the group that the user matched and the shared conditions determine when to show the popup. If either of them has a behavior condition, the website and the app show the popup at the moment the user matches. If neither has one, they show it 5 seconds after the user opens the page or the screen, as with existing popups without behavior conditions. In the example above, the popup is shown 5 seconds after opening the page to a user who started 3 days ago, and at the moment of adding a product to the cart to a user who started 1 year ago.

### Non-functional requirements

#### N1 The delivery server keeps first-use times with no time limit.

In conditions that target long-time users, the first-use time is months or years ago. The delivery server shows only events within 2 months of their occurrence in the list of events and the events of one user (PRD: Retaining and viewing events). However, first-use times older than that must still be usable in delivery conditions.

## Out of scope

- Including use from before the product was embedded in the first-use time

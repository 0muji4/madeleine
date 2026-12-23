# PRD: Showing popups again

## Background

The marketer wants to deliver the message of a popup that was already shown to the same user again after some time. A user who had no plan to buy when the popup was first shown may become interested on a later visit. For example, the marketer wants to show the popup of a sale from December 1 to 31 again 7 days later, also to users who closed it the first time. However, the website and the app currently show the same popup to the same user only once. Therefore, a user who closed the popup the first time never sees it again, even if the delivery period lasts a month. If the marketer registers a copy of the popup with the same content, it can be shown again. With this method, each repetition of the message requires a copy, and the comparison of effects is also split per copy. In Firebase In-App Messaging, the marketer can set the frequency of displaying messages in days ([Firebase](https://firebase.google.com/docs/in-app-messaging/compose-campaign)). In Braze as well, the marketer can make users eligible to receive the same campaign again after a set period ([Braze](https://www.braze.com/docs/user_guide/channels/in_app_messages/faq)). To solve this problem, the product lets the marketer set, for each popup, the days before showing it again.

## Approach

The delivery server of this product keeps the records of displayed popups, with the time of display, without an expiration. Therefore, the delivery server can compute the time since the last display and decide whether it may show the popup to the same user again (Figure 1). The marketer can repeat the same message with one popup, without copying it.

![Figure 1 Comparison of displays with 7 days before showing again and in the current state](images/prd-redisplay-1.svg)

Figure 1: Comparison of displays with the days before showing again set to 7 and in the current state. A user opens a page at 10:00 on 12-01, 12-05, and 12-08, and matches the delivery conditions each time. A filled circle means that the popup is shown, and a dashed circle means that it is not. With 7 days, the delivery server does not show the same popup for 7×24 hours after showing it on 12-01, and shows it again on 12-08. In the current state, it is not shown on 12-08 either.

## New concepts

### Days before showing again

The days before showing again are the number of days after the last display until the same popup can be shown again to the same user. When the marketer enters no number of days, the delivery server treats the days as infinite and shows the popup to the same user only once. The popups registered so far have no number of days, so they are shown only once, as before.

## Requirements

### Functional requirements

#### R1 The delivery server accepts, for each popup, the registration of the days before showing again.

The number of days is an integer from 1 to 365. With 365 days, one popup can repeat even a yearly message, such as a year-end sale.

Table 1 shows an example registration of the popup in the example in the background. The table omits the template fields.

| Setting | Value |
| --- | --- |
| Target page | Pages whose path starts with / (prefix match) |
| Delivery period | 2026-12-01 00:00 – 2026-12-31 23:59 |
| Days before showing again | 7 |

#### R2 The website and the app show the same popup again to users for whom the days before showing again have passed since the last display.

The days pass when the number of days × 24 hours have passed since the last display. As with "past N days" behavior conditions, the days are delimited by time, not by calendar day. If they were delimited by calendar day, the time until the popup can be shown again would vary with the time of the last display. To be shown the popup again, the user must also match the delivery conditions again. The rule that at most one popup is shown per page also applies as it is. The website and the app do not show the popup to users in the control group, even after the days pass. In the comparison of effects, the delivery server counts each user once, from the time the user first matched the delivery conditions, as before.

Table 2 shows an example in which one user opens pages during the delivery period of the popup in Table 1. The user matches the delivery conditions each time.

| Time | Popup |
| --- | --- |
| 12-01 10:00 | Shown (for the first time) |
| 12-05 10:00 | Not shown (4 days since the last display) |
| 12-08 09:59 | Not shown (6 days 23 hours 59 minutes since the last display) |
| 12-08 10:00 | Shown (exactly 7 days since the last display) |

## Out of scope

- Showing popups again at intervals shorter than 1 day (per hour or per session)
- An upper limit on the number of displays to the same user
- Stopping displays by the number of times the user closed the popup

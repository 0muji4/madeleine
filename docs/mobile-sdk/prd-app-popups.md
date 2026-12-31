# PRD: Showing popups in apps

## Background

A message that matches a user's behavior in the app needs to appear right where the user is using the app. Therefore, the marketer wants to show popups in the app as well as on the website. For example, the marketer shows a coupon when a user who added a product to the cart in the app without purchasing it opens the app the next day. If the marketer runs the same campaign on the website, the marketer wants to avoid showing the coupon again in the app to a user who already saw it on the website. However, this product currently shows popups only on the website. Firebase In-App Messaging can show messages in apps, but In-App Messaging supports apps such as iOS and Android apps ([Firebase](https://firebase.google.com/docs/in-app-messaging/?hl=ja)). Therefore, an organization sets up the same campaign in separate tools for the website and the app. Furthermore, the frequency limit of In-App Messaging is set per device ([Firebase](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)), so seeing a message on the website is not reflected in the display in the app. That is, when an organization runs the same campaign on the website and in the app, the setup is split in two, and the display to the same user cannot be controlled as a whole. For these reasons, the marketer cannot show one user a consistent message across the website and the app. To solve this problem, this product also shows its popups in apps.

## Approach

The marketer registers one popup and selects the website and the app as the platforms to show it on. The delivery server records the events of the website and the app together by user ID. Therefore, the rule that the same popup is shown to the same user only once applies across the website and the app (Figure 1).

![Figure 1 Current state compared with the state after showing popups in apps](images/prd-app-popups-1.svg)

Figure 1: Current state compared with the state after showing popups in apps. In the current state, the marketer sets up the same campaign separately, in GTM for the website and in In-App Messaging for the app, and displays in the app are counted per device. After this change, one popup that the marketer registers in the delivery server is shown on the website and in the app, and it is shown to the same user only once, on one of them.

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration, for each popup, of the platforms to show it on and the places to show it on each platform.

The marketer selects one or more platforms from the website, the iOS app, and the Android app. The marketer can select iOS and Android separately because the two apps can have different screen structures. On the website, the place is specified by the page path, as before. In the app, the place is specified by the screen name of the screen view, because app screens have no URL path. Table 1 shows an example in which the popup in the example in the background is registered for both the website and the app. The template fields are omitted.

| Setting | Value |
| --- | --- |
| Platforms | Website, iOS app, Android app |
| Pages to show it on the website | Pages whose path starts with / (prefix match) |
| Screens to show it on in the app | Screens whose screen name is Home |
| Delivery period | 2026-12-21 00:00 to 2026-12-31 23:59 |
| Behavior conditions | add\_to\_cart 1 or more times and purchase fewer than 1 time in the past 1 day |

#### R2 The app shows a popup to users who match its delivery conditions.

The app shows the values of the same template fields as the website. Therefore, the marketer does not need to register the same content separately for the website and the app. The rule that the same popup is shown to the same user only once and the rule that at most one popup is shown on one screen also apply, as on the website. For a logged-in user, the only-once rule applies per user ID, so a popup that was shown on the website is not shown in the app. Table 2 shows an example in which, during the delivery period of the popup in Table 1, two users added a product to the cart on the website on 12-20.

| Time | User | What happened | Popup |
| --- | --- | --- | --- |
| 12-21 10:00 | u-1001 | Opens a page on the website | Shown on the website |
| 12-21 12:00 | u-1001 | Opens Home in the iOS app | Not shown (already shown to u-1001) |
| 12-21 12:00 | u-2002 | Opens Home in the Android app | Shown in the app |

#### R3 The app sends display, click, and close actions of a popup as events that identify the popup.

For the marketer to check the effect of a popup across the website and the app, the actions in the app need to be recorded as the same events as on the website.

### Non-functional requirements

#### N1 The app shows a popup within 1 second after the user meets its behavior conditions.

1 second is a guideline for the upper limit at which the user's flow of thought is not interrupted while waiting for a response to an operation ([Nielsen Norman Group](https://www.nngroup.com/articles/response-times-3-important-limits/)). If the display is later than that, the user has already moved on to the next operation, and the popup interrupts that operation.

#### N2 The app switches the display within 1 minute after a popup is registered or changed, or its delivery period starts or ends.

The marketer specifies the delivery period in minutes. If switching the display took longer than 1 minute, the popup would be shown outside the delivery period that the marketer specified.

## Out of scope

- Popups with display positions or designs only for apps
- Showing popups on pages shown in a WebView in the app
- Push notifications
- A preview of how popups look in apps. The fields of the template are the same as on the website, so the preview on the operator pages is enough to find mistakes in the content and the destination

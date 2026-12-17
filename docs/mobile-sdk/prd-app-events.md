# PRD: Measuring app events

## Background

In organizations that have an app, part of a user's behavior happens in the app. Therefore, the marketer wants to decide which popup to show based also on the behavior in the app. For example, the marketer shows a coupon when a user who added a product to the cart in the app without purchasing it logs in on the website the next day. However, this product currently collects events only from the website. Behavior in the app is collected in Google Analytics (GA4), but GA4 can take 24 to 48 hours to process data ([Google](https://support.google.com/analytics/topic/11171133)). That is, behavior in the app is not collected in this product, and it reaches GA4 up to 2 days later. For these reasons, the marketer cannot show a message that matches the behavior in the app. To solve this problem, this product collects the events that occur in the app directly in the delivery server.

## Approach

This product collects the events of the app in the same delivery server as the website. The events of a logged-in user, whether they occurred on the website or in the app, are recorded as the events of one user by the user ID. Therefore, when the user in the example above logs in on the website, the add\_to\_cart in the app also counts toward the behavior conditions (Figure 1).

![Figure 1 Current state compared with the state after measuring app events](images/prd-app-events-1.svg)

Figure 1: Current state compared with the state after measuring app events. In the current state, the events of the app are collected only in GA4, and they take 24 to 48 hours to appear. After this change, the events of the website and the app are collected in the same delivery server, and the events of a logged-in user are recorded as the events of the user ID (u-1001 here).

## Requirements

### Functional requirements

#### R1 The app measures screen views automatically.

A screen view is an event that occurs when the user displays a screen of the app, and it corresponds to a page view on the website. Screen view is the term that GA4 uses ([Firebase](https://firebase.google.com/docs/analytics/screenviews?hl=ja)). With a method in which the app's code sends a screen view for each screen, views of screens whose code was forgotten are not measured. However, in apps whose screen changes the SDK cannot detect, the app's code sends the screen views. Firebase also tells apps that do not use a separate UIViewController or Activity for each screen to record screen views manually.

#### R2 The app sends custom events with any name, together with event parameters.

Custom events and event parameters are the same as those of the website. If the website and the app give the same event name to the same behavior, behavior conditions count the occurrences on both together.

#### R3 The app attaches the same visitor ID to the events that occur in the same installation.

An app has no browser cookies, so one visitor ID is issued for each installation of the app. When the app is deleted and installed again, its stored data is deleted, so a new visitor ID is issued ([KARTE Developers](https://developers.karte.io/docs/karte-for-app-visitor_id-lifecycle)). Only logged-in users can be treated as the same user across installations.

#### R4 The app sends the events of a logged-in user linked to that user's user ID.

A logged-in user has the same user ID even after installing the app again or when using the website or another device. Therefore, the delivery server can record the events linked to the same user ID as the events of one user. The app does not link the events after a logout to the user ID. This is so that, when another person uses the device, that person's behavior is not counted as the behavior of the previous member. Table 1 shows the events of the user in the example in the background.

| Time | Where it occurred | Visitor ID | User ID | Event |
| --- | --- | --- | --- | --- |
| 12-20 21:03 | iOS app | v-a81c | u-1001 | add\_to\_cart |
| 12-21 10:00 | Website | v-7f3a | u-1001 | page\_view |

The delivery server records the events of v-a81c and v-7f3a as the events of u-1001. Therefore, at 12-21 10:00, add\_to\_cart in the past 1 day counts as 1.

### Non-functional requirements

#### N1 The app displays its screens as usual and accepts operations even when the delivery server is down.

The delivery server goes down during updates and failures. If the app's screens and operations stopped to wait for sending events, an outage of the delivery server would become an outage of the app.

#### N2 The app resends the events that occurred while it was offline or while the delivery server was down, once it can send them, within 72 hours of their occurrence.

Apps are also used on subways and airplanes, so they stay offline longer than websites. If the events of that time were not resent, the behavior while offline would not be recorded. 72 hours is the same as the upper limit to which GA4 accepts events that arrive late from devices that were offline ([Google](https://support.google.com/analytics/topic/11171133)). The events to resend use the device's storage, so there is an upper limit on how long they are kept.

#### N3 The app also sends the events that occurred just before it moved to the background to the delivery server.

The events just before the user leaves the app show what the user did last. The OS can terminate an app in the background, and then the events are not sent until the next launch. Therefore, the app sends these events when it moves to the background.

## Out of scope

- Apps built with Flutter or React Native
- Collecting the events of pages shown in a WebView in the app with the same visitor ID as the app's events
- Showing popups in apps

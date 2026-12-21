# 3. The proposed product

## Overview

We are building the web engagement tool defined in Document 2 as open source software for organizations that run websites and mobile apps. The goal of this product is to let an organization's marketers deliver engagements whose delivery conditions use behavior stored per user to websites and apps through one mechanism, and check the effectiveness of those engagements. The three parts of this goal correspond one to one to the three problems in Document 1. Using stored behavior as delivery conditions corresponds to Problem 1, delivering to websites and apps through one mechanism corresponds to Problem 2, and checking effectiveness corresponds to Problem 3.

This product consists of two parts: SDKs that engineers embed in sites and apps, and a delivery server that the organization runs on its own server. We divide this product into eight features and build them one at a time, starting with event measurement.

## Audience and scope

The people who use this product are the marketers and engineers of organizations that run websites and apps. Engineers embed the SDKs in sites and apps and run the delivery server on the organization's server. Marketers register engagements on the delivery server and check their effectiveness. The product targets websites that the organization runs and iOS and Android apps. Users include people who use the site or app without logging in.

One delivery server handles only the events of one organization's site and apps. Engineers run the delivery server on one server that the organization provides. The setup in front of the delivery server (such as whether there is a load balancer or a CDN) differs by organization, so the delivery server receives values that depend on the setup through its configuration. The organization can keep measured events until it decides to delete them.

We first embed this product in the website and app that Suzuki runs. Hundreds of thousands of users a day use this app across iOS and Android, and about the same number of users use the website. We set the scale in each feature's requirements based on this usage.

## Components

This product consists of two parts: the SDK and the delivery server (Figure 3). Engineers embed the SDK in each of the website, the iOS app, and the Android app, and run the delivery server on the organization's server. When a user uses the site or app, the SDK sends events to the delivery server, and the delivery server delivers engagements to the SDK. Marketers register engagements on the delivery server and check their effectiveness. An engagement here is a pair of display content and delivery conditions, and the display format is limited to popups. This is because the popup format alone is enough to verify all four roles in Document 2, and adding display formats does not add to the roles that this product covers. The DD of each feature decides how to divide the four roles between the SDK and the delivery server.

![Figure 3: Components of the proposed product](images/product-3.svg)

Figure 3: Components of the proposed product. Engineers embed the three SDKs and run the delivery server on the organization's server. Marketers register engagements on the delivery server and check their effectiveness. The two-way arrows between the SDKs and the delivery server show event sending and engagement delivery.

## Feature list

We build this product as the following eight features. Each feature is a unit that, when complete, lets a marketer or an engineer try one new operation. We ordered the features so that each feature depends only on the features before it.

### Feature 1: Measuring events

When Feature 1 is complete, this product measures page views on the website and custom events that engineers specify, and marketers can view them per user in order of occurrence. Of the roles in Document 2, this feature covers storing behavior data per user.

To solve Problem 1 in Document 1 and use behavior stored per user as delivery conditions, this product first needs to store each user's behavior in a form that marketers can view within a few seconds of its occurrence. Features 4 and 5, which handle delivery conditions, and Feature 7, which checks effectiveness, all depend on this storage. Therefore, Feature 1 comes first.

### Feature 2: Live view

When Feature 2 is complete, marketers can check, within 10 seconds of the events occurring, the number of users currently using the website, the pages those users are viewing, and the number of events they generate. This feature aggregates and shows the per-user behavior data that Feature 1 stores.

In Feature 1, the marketer selects users one at a time and views that user's events. In contrast, in Feature 2, the marketer can check the number of users who generated events in the past 30 minutes, together with the number of users per page and the number of events per event name. Before creating delivery conditions in Features 4 and 5, the marketer can use the live view to check roughly how many users are on which pages and events. Therefore, Feature 2 comes before the delivery condition features.

### Feature 3: Popups

When Feature 3 is complete, marketers can deliver engagements registered on the delivery server to the website without a release. This feature covers delivering engagements.

On the website, marketers can also deliver popups without a release by using GTM from Document 1. Therefore, what marketers can do with Feature 3 alone is the same as delivery with GTM. Feature 3 serves as the base for later features. Features 4 and 5 add delivery conditions that use behavior to the delivery in Feature 3. Feature 6 extends the same delivery mechanism to apps. Feature 7 uses the engagements that Feature 3 delivers as the target of comparison.

### Feature 4: In-session delivery conditions

When Feature 4 is complete, marketers can use the behavior that a user performed in the session (the series of actions from when the user starts using the site or app until 30 minutes pass without activity) as delivery conditions. This feature covers delivery based on behavior data.

This feature solves the part of Problem 1 in which engineers need to write code for each campaign to use multiple recent actions as delivery conditions. In Feature 4, marketers specify in-session behavior conditions when they register an engagement on the delivery server. Feature 4 combines the behavior that Feature 1 stores with the delivery of Feature 3, so it comes after Feature 3.

### Feature 5: Linking user IDs and cross-session delivery conditions

When Feature 5 is complete, engineers can link the user ID of a logged-in user to the visitor ID, and marketers can use cumulative behavior across sessions as delivery conditions. This feature covers storing behavior data per user and delivery based on behavior data.

This feature solves the part of Problem 1 in which marketers need to wait for GA4 aggregation to use cumulative behavior as delivery conditions. In Feature 5, cumulative behavior is also reflected in delivery conditions within a few seconds of its occurrence. To combine behavior across sessions, this product needs to identify the same user across multiple sessions and browsers. Therefore, Feature 5 comes after Feature 4, which handles only in-session behavior.

### Feature 6: Mobile SDK

When Feature 6 is complete, marketers and engineers can use Features 1 to 5 in iOS and Android apps as well. This feature extends the roles that Features 1 to 5 cover to apps.

This feature solves Problem 2 in Document 1. In Feature 6, marketers register website and app engagements on one delivery server. For logged-in users, marketers can use the user IDs linked in Feature 5 to combine the same user's website and app behavior in delivery conditions.

We build Features 1 to 5 on the website first because the website can be released without store review, so we can try each feature in short cycles. In Feature 6, we reproduce on iOS and Android apps the behavior of Features 1 to 5 that has settled on the website.

### Feature 7: Measuring effectiveness

When Feature 7 is complete, marketers can set a control group and check the effectiveness of engagements. This feature covers setting a control group.

This feature solves Problem 3 in Document 1. In Feature 7, marketers set a control group when they register an engagement, and compare the behavior of users in the control group with the behavior of users who received the engagement. Feature 7 uses the engagements that Features 3 to 5 deliver as targets of comparison on both the website and the app, so it comes after Feature 6.

### Feature 8: Delivery conditions on user attributes

When Feature 8 is complete, marketers can use the user's country, language, app version, user properties, and first-use time as delivery conditions. User properties are values that the website or the app holds for each user, such as a membership rank. This feature covers delivering engagements.

This feature supplements the solution to Problem 2 in Document 1. In In-App Messaging, marketers can narrow down users by app version, user properties, and country ([Firebase](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging)). In Remote Config, marketers can also use the device language and the time of first open in addition to these ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). With Features 1 to 7 alone, organizations cannot move engagements that use these conditions to this product. If an organization keeps using In-App Messaging for those engagements, it is left using separate tools for the website and the apps. Feature 8 adds conditions to the delivery that Feature 6 unified across the website and the apps, so it comes after Feature 6.

### Overall picture

Figure 4 shows the overall picture of this product after all eight features are built. Each feature adds components to the SDK and the delivery server. Feature 1 builds event intake and recording. On top of that, Features 2 to 8 add the live view, engagement registration and delivery, delivery conditions, linking user IDs, the mobile SDKs, effect comparison, and delivery conditions on user attributes.

![Figure 4: Overall picture of the product after all eight features are built](images/product-4.svg)

Figure 4: Overall picture of the product after all eight features are built. The left side shows the user's device, the center shows the website's load balancer and existing systems, and the right side shows the delivery server. The number at the top right of each component is the feature that adds that component. Solid frames are components of this product, and dashed frames are existing components of the website. The delivery server runs separately from the website's API server and DB. The website and the apps exchange events and engagements with the delivery server through the website's load balancer.

## References

- Google, "[\[GA4\] Sessions](https://support.google.com/analytics/answer/12798876?hl=ja)", Analytics Help

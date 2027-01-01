# 3. The proposed product

## Overview

We are building a web engagement tool as open source software for organizations that run websites and mobile apps. The goal of this product is to let an organization's marketers choose users by behavior and attributes, deliver engagements that do not get in the users' way through one mechanism common to websites and apps, and check the effectiveness of those engagements. Choosing users by behavior corresponds to Problem 1 in Document 1, one mechanism common to websites and apps corresponds to Problem 2, not getting in the users' way corresponds to Problem 3, and checking effectiveness corresponds to Problem 4.

This product consists of two parts: SDKs that engineers embed in sites and apps, and a delivery server that the organization runs on its own server.

## Audience and scope

The people who use this product are the marketers and engineers of organizations that run websites and apps. Engineers embed the SDKs in sites and apps and run the delivery server on the organization's server. Marketers register engagements on the operator pages of the delivery server and check their effectiveness. This product delivers engagements to websites that the organization runs and to iOS and Android apps, including to users who use the site or app without logging in.

We first embed this product in the website and app that Suzuki runs. Hundreds of thousands of users a day use this app across iOS and Android, and about the same number of users use the website. We set the scale in each feature's requirements based on this usage.

One delivery server handles only the events of one organization's site and apps, and runs on one server that the organization provides. One server can process the events of this scale, and running on one server needs no mechanism for sharing records and images among servers. The setup in front of the delivery server, such as whether there is a load balancer or a CDN, differs by organization, so the organization configures the values that depend on the setup on the delivery server. Measured events can remain until the organization decides to delete them. An organization can need past events to investigate abuse, to find the causes of failures, and to keep the records that laws or internal rules require, and the period for which it needs them differs by organization.

## Components

Figure 3 shows the relationship between the SDKs and the delivery server. When a user uses the site or app, the SDK sends events to the delivery server, and the delivery server delivers engagements to the SDK. Marketers register an engagement as a pair of display content and delivery conditions. Popups are the only display format. This is because popups alone are enough to verify all four roles in Document 2, and adding display formats does not add to the roles of this product. The DD of each feature decides how to divide the four roles between the SDK and the delivery server.

![Figure 3: Components of the proposed product](images/product-3.svg)

Figure 3: Components of the proposed product. Engineers embed the three SDKs and run the delivery server on the organization's server. Marketers register engagements on the delivery server and check their effectiveness. The two-way arrows between the SDKs and the delivery server show event sending and engagement delivery.

## Feature list

We build this product as the following ten features. Each feature is a unit that, when complete, lets a marketer or an engineer try one new operation, and the features are in an order in which each one needs only the features before it. Features 1 to 3 store behavior data and make it viewable, Features 4 to 8 solve the four problems in Document 1, and Features 9 and 10 fill the remaining gaps. The following features cover the four roles in Document 2.

| Role | Features that cover it |
| --- | --- |
| Storing behavior data per user | Features 1 and 6 |
| Delivery based on behavior data and attributes | Features 5, 6, and 10 |
| Delivering engagements | Features 4 and 9 |
| Measuring effectiveness | Feature 8 |

Of the others, Features 2 and 3 build the pages that marketers use, and Feature 7 extends Features 1 to 6 to apps.

### Feature 1: Measuring events

Both delivering engagements and measuring their effectiveness need behavior data per user. Therefore, we first build a mechanism that measures events on the website and stores them per user in order of occurrence. It measures page views and the custom events that engineers specify. Problem 1 in Document 1 was that past behavior could not be used in delivery conditions until GA4 had processed it, so stored events can be viewed within a few seconds of their occurrence. When Feature 1 is complete, engineers can check the events of one selected user in order of occurrence.

### Feature 2: Operator pages

Only engineers who can log in to the host of the delivery server can open the pages of Feature 1. As it is, marketers would have to ask engineers every time they register an engagement or check its effectiveness. However, the pages show the behavior of users and the settings of engagements, so they cannot be open to everyone. Therefore, Feature 2 builds operator pages that only marketers and engineers who have logged in can open. When Feature 2 is complete, marketers can open the operator pages in the browsers of their own devices.

### Feature 3: Live view

On the operator pages up to Feature 2, marketers can check only the events of one selected user. To decide delivery conditions, marketers also need to know roughly how many users are on which pages and events, because an engagement on a page with few users is rarely shown. Therefore, Feature 3 shows on the operator pages the number of users who generated events in the past 30 minutes, together with the number of users per page and the number of events per event name. When Feature 3 is complete, marketers can check how the website is being used right now, within 10 seconds of the events occurring.

### Feature 4: Popups

Problem 3 in Document 1 was that GTM could not control how many times an engagement is shown or how many are shown at the same time. Controlling them requires keeping the registered engagements and the records of shown engagements in one place. Therefore, in Feature 4, marketers register popups on the operator pages, and the delivery server delivers them to the website and records that they were shown. The website shows the same popup to the same user only once, and shows at most one popup on a page. When a user matches the delivery conditions of several popups, the website shows the most recently registered one. When Feature 4 is complete, marketers can specify the pages and the delivery period and show popups without releasing the website.

### Feature 5: In-session delivery conditions

The delivery conditions of Feature 4 are only pages and the delivery period, so marketers cannot choose users by behavior. As Problem 1 in Document 1 describes, using multiple recent actions as conditions with free tools required engineers to write code for each campaign. Therefore, Feature 5 makes the in-session part of the behavior that Feature 1 stores available as delivery conditions. A session is the series of actions from when a user starts using the site or app until 30 minutes pass without activity ([Google](https://support.google.com/analytics/answer/12798876?hl=ja)). When Feature 5 is complete, marketers can specify conditions such as "viewed a product page three times in this session" without writing code. They can list several conditions, and deliver to users who meet all of them or to users who meet any of them.

### Feature 6: Linking user IDs and cross-session delivery conditions

With Feature 5, marketers cannot use behavior from earlier sessions as conditions. To combine behavior across sessions, the delivery server needs to identify the same user even when the session or the browser changes. Therefore, Feature 6 lets engineers link the user ID of a logged-in user to the visitor ID. When Feature 6 is complete, marketers can use cumulative behavior across sessions as delivery conditions. Unlike waiting for GA4 to process data, cumulative behavior is also reflected in the conditions within a few seconds of its occurrence. This solves Problem 1 in Document 1 on the website.

### Feature 7: Mobile SDK

Measurement and delivery up to Feature 6 work only on the website. If the organization keeps using a separate tool for the app, Problem 2 in Document 1 remains: the marketer configures the same engagement twice, and the tools treat the same user separately. Therefore, Feature 7 builds SDKs for iOS and Android and makes the measurement and delivery of Features 1 to 6 available in apps. When Feature 7 is complete, marketers can register website and app engagements on one delivery server and, for logged-in users, use the combined behavior on the website and in the app as delivery conditions.

We build for the website first, instead of for the website and apps at the same time, because the website can be released without store review, so we can try each feature in short cycles. The apps reproduce the behavior that has settled on the website.

### Feature 8: Measuring effectiveness

With the features up to Feature 7, marketers can deliver engagements on the website and in apps to users chosen by behavior. However, they cannot yet check whether an engagement had an effect, so Problem 4 in Document 1 remains. Therefore, Feature 8 lets marketers set a control group that does not see the engagement when they register it. After the delivery ends, the delivery server compares the behavior of the users in the treatment group, who see the engagement, with the behavior of the users in the control group, and judges only once whether the difference is unlikely to arise by chance. When Feature 8 is complete, marketers can check the effectiveness of an engagement from this verdict.

### Feature 9: Showing popups again, priority, and suppression

As the kinds of engagements increase, the display rules of Feature 4 alone are no longer enough. Under the rule that shows the most recently registered popup, a user who added an item to the cart sees the guidance on a year-end sale registered later instead of the coupon. Under the rule that shows a popup only once, a user who closed the guidance the first time cannot see it again after becoming interested. There are also situations in which no popup should appear, such as in the middle of a payment.

Therefore, Feature 9 lets marketers set the priority of a popup and the number of days until it is shown to the same user again. It also lets engineers suppress popups in situations in which they should not appear. These rules also apply to app engagements and to engagements with a control group, so we build Feature 9 after Features 7 and 8.

### Feature 10: Delivery conditions on user attributes

The delivery conditions up to Feature 9 cannot use the attributes of users. In In-App Messaging, on the other hand, marketers can narrow down users by attributes. If an organization keeps using In-App Messaging for engagements that use attributes, part of Problem 2 in Document 1, using separate tools for the web and the app, remains. Therefore, Feature 10 makes the user's country, language, app version, first-use time, and user properties available as delivery conditions. User properties are values that the website or the app holds for each user, such as a membership rank. Marketers can combine conditions on attributes with behavior conditions, and deliver to users such as "paying members, or users who added an item to the cart" and "users who are not paying members". When Feature 10 is complete, organizations can also move engagements that use attributes to this product.

### Overall picture

Figure 4 shows the overall picture of this product after all ten features are built. Feature 1 builds event intake and recording, and Features 2 to 10 add components on top of them.

![Figure 4: Overall picture of the product after all ten features are built](images/product-4.svg)

Figure 4: Overall picture of the product after all ten features are built. The left side shows the user's device, the center shows the website's load balancer and existing systems, and the right side shows the delivery server. The number at the top right of each component is the feature that adds that component. Solid frames are components of this product, and dashed frames are existing components of the website. The delivery server runs separately from the website's API server and DB. The website and the apps exchange events and engagements with the delivery server through the website's load balancer.

## References

- Google, "[\[GA4\] Sessions](https://support.google.com/analytics/answer/12798876?hl=ja)", Analytics Help

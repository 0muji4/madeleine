# 1. Web engagement work and its problems

## Overview

Engagement (web engagement) means showing popups, coupons, and similar content on the screens of a site or app to guide users toward actions such as purchases or member registration ([Onamae.com](https://www.onamae.com/business/article/27334/)). For example, on e-commerce sites, about 70% of the users who add an item to the cart leave the site without buying it ([Salesforce](https://www.salesforce.com/jp/commerce/cart-abandonment/)). Showing a coupon when such a user visits the site again is one form of web engagement. For engagements to produce results, the marketer needs to choose the users who need guidance, show the guidance without getting in their way, and check its effectiveness.

Even without a dedicated tool, an organization can cover everything from measurement to checking effectiveness to some extent by combining tools that Google provides for free. However, this combination has no mechanism that records user behavior, shown engagements, and assignments to the compared groups per user in one place. Therefore, the marketer cannot choose users by multiple recent actions, and has to configure the same engagement separately for the web and the app. In addition, on the web, the organization has to prepare its own mechanism to control how often and how many engagements are shown, and another to check their effectiveness.

## Basis of comparison

This document considers an organization that does engagement by combining the following four tools, without a dedicated tool. The four tools cover the stages of measurement, delivery, and checking effectiveness, and Google provides all of them for free. This document compares against this combination because it covers each stage with a tool even without a dedicated one.

| Tool | Stage it covers | Target |
| --- | --- | --- |
| Google Analytics 4 (GA4) | Measurement | Web, app |
| Google Tag Manager (GTM) | Engagement delivery | Web |
| Firebase In-App Messaging | Engagement delivery | iOS, Android |
| Firebase A/B Testing | Checking effectiveness | iOS, Android |

## Workflow stages

This organization runs engagement in the following four stages.

1. Measurement: The organization adds the GA4 measurement tag to its site and the GA4 SDK to its app, and measures user events. The marketer can check aggregated values in GA4 reports and check each user's behavior in chronological order in the user explorer ([Shimada, 2025](https://webtan.impress.co.jp/e/2025/11/10/50322)).
2. Planning campaigns and configuring delivery: On the web, the marketer configures tags and triggers in GTM. In the app, the marketer configures targeting and triggers in an In-App Messaging campaign. With GTM, the organization can add and update tags without editing the site's code ([Google](https://developers.google.com/tag-manager?hl=ja)). With In-App Messaging, the organization can change the message style, targeting, and schedule in the Firebase console ([Firebase](https://firebase.google.com/docs/in-app-messaging/explore-use-cases?hl=ja)). In both cases, the organization can change engagements without releasing the site or app.
3. Showing engagements: On the web, HTML and JavaScript written in a GTM Custom HTML tag show the popup. In the app, In-App Messaging templates (card, modal, image only, banner) show the engagement.
4. Checking effectiveness: In the app, the organization can use Firebase A/B Testing to determine whether a message variant is more effective than the baseline ([Firebase](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging?hl=ja)). On the web, Google Optimize, the A/B testing tool that Google provided, ended on September 30, 2023, and Google instead provides integrations between GA4 and third-party A/B testing tools ([Google](https://support.google.com/analytics/answer/12979939)).

## Problems in each stage

This combination has the following four problems.

### Problem 1: The behavior available for delivery conditions is limited to the latest event or to aggregates that take time to process

As a trigger in In-App Messaging, the marketer specifies either a default event or an event recorded in Google Analytics ([Firebase](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)). To narrow down users by past behavior, the marketer uses GA4 audiences. However, audiences are made from data that GA4 has processed, and GA4 can take 24 to 48 hours to process data ([Google](https://support.google.com/analytics/answer/11198161)). Therefore, the marketer cannot specify, with tool settings alone, a condition that combines multiple recent actions, such as "users who viewed a product page three times in this session". To use this condition, engineers need to implement, for each campaign, code that counts the actions and sends an event when the condition is met, and then release the app.

On the web, the built-in triggers of GTM use what happened on the current page as conditions, such as page views, clicks, and form submissions ([Google](https://support.google.com/tagmanager/topic/7679108?hl=ja)). To use behavior across pages as a condition, engineers need to write JavaScript that records the behavior in cookies ([Portent](https://portent.com/blog/analytics/how-to-implement-cookie-exceptions-and-triggers-in-gtm.htm)).

### Problem 2: Because the web and the app use separate tools, the marketer configures the same engagement twice, and the tools treat the same user separately

In-App Messaging supports only iOS, Android, and Flutter apps ([Firebase](https://firebase.google.com/docs/in-app-messaging/?hl=ja)). Therefore, the marketer configures the same engagement in GTM for the web and in In-App Messaging for the app. The two tools are also configured in different ways. For the app, the marketer chooses a template to make an engagement, and can narrow down users by country, device language, app version, time of first open, and user properties ([Firebase](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging?hl=ja)). For the web, the organization needs to write the JavaScript that shows the popup in a GTM Custom HTML tag ([Classmethod](https://dev.classmethod.jp/articles/google-tag-manager-advertise-html-distribute/)). To use an attribute such as a membership rank as a condition, the site has to pass its value to GTM on every page ([Google](https://developers.google.com/tag-platform/tag-manager/datalayer?hl=ja)).

In addition, the two tools do not share their records of users. The marketer cannot use behavior in the app as a delivery condition on the web. In-App Messaging also sets the display frequency limit per device ([Firebase](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)), so an engagement that a user has already seen on the web does not change the display frequency in the app.

### Problem 3: On the web, the marketer cannot control how many times an engagement is shown or how many are shown at the same time

While a popup is shown, it covers part of the page. When the same guidance appears again and again, or several pieces of guidance appear at the same time, the site becomes hard to use. However, GTM offers only three firing options for tags: unlimited, once per event, and once per page ([Google](https://support.google.com/tagmanager/answer/6279951?hl=ja)). Therefore, with tool settings alone, the marketer can neither show an engagement only once to the same user nor choose one engagement to show when the conditions of several are met.

### Problem 4: On the web, the organization needs to prepare a separate mechanism to check the effectiveness of engagements

In the app, the marketer can compare several variants of an engagement with Firebase A/B Testing. On the web, however, Google no longer offers a free A/B testing tool after the end of Google Optimize ([Google](https://support.google.com/analytics/answer/12979939)). Therefore, to compare a group that sees an engagement with a group that does not on the web, the organization needs to adopt a third-party tool or write its own logic that assigns users at random. With its own logic, the organization also has to calculate whether the difference between the groups arose by chance. If the marketer compares before and after the engagement without making groups, the marketer cannot distinguish changes caused by factors such as the season from the effect of the engagement, and may overestimate or underestimate the effect ([BrainPad, 2025](https://speakerdeck.com/brainpadpr/effect-verification-causal-inference)).

## Conclusion

The four problems arise because no mechanism records user behavior, shown engagements, and assignments to the compared groups per user in one place common to the web and the app (Figure 1). Behavior collects in GA4, but the delivery tools cannot use past behavior as delivery conditions until GA4 finishes processing it (Problem 1). The delivery tools are split between the web and the app and do not share their records of users (Problem 2). GTM on the web does not record which engagement it showed to which user, so the marketer cannot control how often and how many engagements are shown (Problem 3). Neither GTM nor GA4 can assign users to groups and record the assignments, so on the web the organization has to prepare a separate mechanism to check effectiveness (Problem 4).

![Figure 1: Engagement setup that combines free tools](images/problems-1.svg)

Figure 1: Engagement setup that combines free tools. Solid arrows show the flow of events and engagements, and the dashed arrow shows the flow in which GA4 audiences are used as delivery conditions. Red text and the red dashed frame show the problems that occur at those points.

## References

- Onamae.com, "[What is a scenario in web engagement? Its purpose and key points for creating one](https://www.onamae.com/business/article/27334/)"
- Keiko Shimada (2025), "[N1 analysis with the GA4 user explorer: how to gain deep user insights](https://webtan.impress.co.jp/e/2025/11/10/50322)", Web Tantousha Forum
- Google, "[Google Tag Manager overview](https://developers.google.com/tag-manager?hl=ja)"
- Google, "[\[GA4\] Data freshness](https://support.google.com/analytics/answer/11198161)"
- Google, "[Trigger types](https://support.google.com/tagmanager/topic/7679108?hl=ja)"
- Google, "[Tag firing options](https://support.google.com/tagmanager/answer/6279951?hl=ja)"
- Google, "[The data layer](https://developers.google.com/tag-platform/tag-manager/datalayer?hl=ja)"
- Google, "[Google Optimize sunset](https://support.google.com/analytics/answer/12979939)"
- Firebase, "[Firebase In-App Messaging](https://firebase.google.com/docs/in-app-messaging/?hl=ja)"
- Firebase, "[Explore use cases for Firebase In-App Messaging](https://firebase.google.com/docs/in-app-messaging/explore-use-cases?hl=ja)"
- Firebase, "[Compose a campaign](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)"
- Firebase, "[Create In-App Messaging experiments with A/B Testing](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging?hl=ja)"
- Portent, "[How to Implement Cookie Exceptions and Triggers in GTM](https://portent.com/blog/analytics/how-to-implement-cookie-exceptions-and-triggers-in-gtm.htm)"
- Salesforce, "[What is cart abandonment? Its main causes and three points for preventing it](https://www.salesforce.com/jp/commerce/cart-abandonment/)"
- Classmethod, "[Delivering HTML tags for ads with Google Tag Manager](https://dev.classmethod.jp/articles/google-tag-manager-advertise-html-distribute/)"
- BrainPad Inc. (2025), "[\[New graduate training material\] Effect verification\_Causal inference](https://speakerdeck.com/brainpadpr/effect-verification-causal-inference)", Speaker Deck

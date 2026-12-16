# 1. Web engagement work and its problems

## Overview

Even an organization that does engagement without a dedicated tool can use tools, to some extent, for each stage from measurement to checking effectiveness by combining tools that Google provides for free. Engagement (web engagement) here means that an organization shows popups, coupons, and similar content on the screens of its site or app to guide users toward actions such as purchases or member registration ([Onamae.com](https://www.onamae.com/business/article/27334/)).

However, in this combination, the tool that collects behavior data and the tool that delivers engagements are separate, and the delivery tool is also split between the web and the app. Because of this structure, the organization cannot use a user's multiple recent actions as delivery conditions, and cannot handle engagements for the same user on the web and in the app based on one set of behavior data. In addition, on the web, the organization needs to prepare a separate mechanism to check the effectiveness of engagements.

## Basis of comparison

As an organization that does not use a dedicated tool, this document considers an organization that combines the following four tools for engagement. The four tools cover the stages of measurement, delivery, and checking effectiveness, and Google provides all of them for free. Among the setups that an organization can take without a dedicated tool, this document compares against this combination because it covers each stage with a tool.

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

This combination has the following three problems.

### Problem 1: The behavior data available for delivery conditions is limited to the latest event or to aggregates that take time to process

In In-App Messaging, the marketer specifies as a trigger either a default event or an event recorded in Google Analytics ([Firebase](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)). To narrow down users by past behavior, the marketer uses GA4 audiences. However, GA4 can take 24 to 48 hours to process data ([Google](https://support.google.com/analytics/answer/11198161)). In addition, the GA4 developer documentation explains that audience exports update membership once a day ([Google](https://developers.google.com/analytics/devguides/reporting/data/v1/audience-export-expectations?hl=ja)). We could not confirm in the Firebase documentation how often the audiences used for In-App Messaging targeting are updated. However, these audiences are also based on data that GA4 has processed. Therefore, the marketer cannot specify, with tool settings alone, a condition that combines multiple recent actions, such as "users who viewed a product page three times in this session". To use this condition, engineers need to implement, for each campaign, app code that counts the actions and sends an event when the condition is met, and then release the app. On the web as well, GTM triggers fire tags on conditions such as page views and clicks ([Xserver](https://www.xserver.ne.jp/bizhp/google-tag-manager)), so to use behavior across pages as a condition, the marketer needs to write JavaScript that records and counts the behavior.

### Problem 2: Because the web and the app use separate tools, the organization cannot handle engagements for the same user with one set of behavior data

In-App Messaging supports iOS, Android, and Flutter apps ([Firebase](https://firebase.google.com/docs/in-app-messaging/?hl=ja)). Therefore, the organization uses GTM for web engagements and In-App Messaging for app engagements, and configures the same campaign separately in the two tools. In-App Messaging sets the display frequency limit per device ([Firebase](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)), so the fact that a user saw an engagement on the web is not reflected in the display frequency in the app. In addition, on the web, the organization needs to write JavaScript in a GTM Custom HTML tag that creates the popup elements and repositions them within the page ([Classmethod](https://dev.classmethod.jp/articles/google-tag-manager-advertise-html-distribute/)). Therefore, even for the same engagement, the organization writes code on the web and configures a template in the app.

### Problem 3: On the web, the organization needs to prepare a separate mechanism to check the effectiveness of engagements

In the app, the organization can compare engagement variants with the baseline in Firebase A/B Testing. On the web, Google no longer offers a free A/B testing tool after the end of Google Optimize ([Google](https://support.google.com/analytics/answer/12979939)). Therefore, to compare a group that sees an engagement on the web with a group that does not, the organization needs to adopt a third-party tool or write its own logic that assigns users at random. If the marketer settles for a before-and-after comparison, the marketer cannot distinguish changes caused by background factors such as the season from the effect of the campaign, and may overestimate or underestimate the effect ([BrainPad, 2025](https://speakerdeck.com/brainpadpr/effect-verification-causal-inference)).

## Conclusion

The three problems arise because the tool that collects behavior data and the tool that delivers engagements are separate (Figure 1). Behavior data collects in GA4, and delivery conditions can use only the events that the delivery tool receives on the spot or the aggregates that GA4 takes time to process (Problem 1). The delivery tools are split between the web and the app, so the organization cannot handle engagements for the same user with one set of behavior data (Problem 2). The mechanism to check effectiveness also exists only for the app, and the organization prepares one separately for the web (Problem 3).

![Figure 1: Engagement setup that combines free tools](images/problems-1.svg)

Figure 1: Engagement setup that combines free tools. Solid arrows show the flow of events and engagements, and the dashed arrow shows the flow in which GA4 audiences are used as delivery conditions. Red text and the red dashed frame show the problems that occur at those points.

Therefore, the problems of an organization that does not use a dedicated tool come down to this: the tool that collects behavior data and the tool that delivers engagements are separate, and the delivery tool is also split between the web and the app.

## References

- Onamae.com, "[What is a scenario in web engagement? Its purpose and key points for creating one](https://www.onamae.com/business/article/27334/)"
- Keiko Shimada (2025), "[N1 analysis with the GA4 user explorer: how to gain deep user insights](https://webtan.impress.co.jp/e/2025/11/10/50322)", Web Tantousha Forum
- Google, "[Google Tag Manager overview](https://developers.google.com/tag-manager?hl=ja)"
- Google, "[\[GA4\] Data freshness](https://support.google.com/analytics/answer/11198161)"
- Google, "[Audience export data expectations](https://developers.google.com/analytics/devguides/reporting/data/v1/audience-export-expectations?hl=ja)"
- Google, "[Google Optimize sunset](https://support.google.com/analytics/answer/12979939)"
- Firebase, "[Firebase In-App Messaging](https://firebase.google.com/docs/in-app-messaging/?hl=ja)"
- Firebase, "[Explore use cases for Firebase In-App Messaging](https://firebase.google.com/docs/in-app-messaging/explore-use-cases?hl=ja)"
- Firebase, "[Compose a campaign](https://firebase.google.com/docs/in-app-messaging/compose-campaign?hl=ja)"
- Firebase, "[Create In-App Messaging experiments with A/B Testing](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging?hl=ja)"
- Xserver, "[What is Google Tag Manager? What it can do, how to set it up, and how to use it](https://www.xserver.ne.jp/bizhp/google-tag-manager)"
- Classmethod, "[Delivering HTML tags for ads with Google Tag Manager](https://dev.classmethod.jp/articles/google-tag-manager-advertise-html-distribute/)"
- BrainPad Inc. (2025), "[\[New graduate training material\] Effect verification\_Causal inference](https://speakerdeck.com/brainpadpr/effect-verification-causal-inference)", Speaker Deck

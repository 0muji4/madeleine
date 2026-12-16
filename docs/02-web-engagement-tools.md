# 2. Web engagement tools

## Overview

The three problems in Document 1 arose because the tool that collects behavior data and the tool that delivers engagements are separate, and the delivery tool is also split between the web and the app. In this set of documents, a web engagement tool is a product that provides the following four roles as one mechanism common to the web and the app. The four roles are storing behavior data per user, delivering engagements, delivery based on behavior data, and setting a control group. When an organization uses a web engagement tool, Problems 1 to 3 are resolved. The marketer can register web and app engagements in one tool and, while a user is using the site or app, deliver engagements using that user's recent behavior as delivery conditions.

The term "web engagement tool" is also in general use. The IT Select editorial team (2026) describes web engagement tools as products that help increase conversions by showing popups, reaching out through chat, and similar actions according to visitors' behavior data ([IT Select editorial team, 2026](https://www.itmedia.co.jp/itselect/web-customer-service/)). This description includes chat, but this set of documents defines web engagement tools by the four roles above.

## Structure of a web engagement tool

Figure 2 shows the workflow when an organization uses a web engagement tool. In Figure 1 of Document 1, behavior data collected in GA4, and engagements were delivered from GTM on the web and from In-App Messaging in the app. In Figure 2, on both the web and the app, everything from storing events to delivering engagements happens inside the web engagement tool. The marketer registers engagements in the web engagement tool and checks their effectiveness. Engineers install the web engagement tool on the site and app first. However, engineers still have work to do when adding a new display format.

![Figure 2: Workflow when using a web engagement tool](images/web-engagement-tools-2.svg)

Figure 2: Workflow when using a web engagement tool. Green text shows the problems in Document 1 that each role resolves. The dashed lines show the work that engineers do first.

## Solutions by problem

The four roles correspond to the problems in Document 1 as follows.

| Problem | Roles that resolve it |
| --- | --- |
| Problem 1: The behavior data available for delivery conditions is limited | Storing behavior data per user, delivery based on behavior data |
| Problem 2: The web and the app use separate tools | Storing behavior data per user, delivering engagements |
| Problem 3: The web has no mechanism to check effectiveness | Setting a control group |

### Solving Problem 1: Storing behavior data and delivery based on behavior data

In a web engagement tool, user events are stored per user in order of occurrence, as they are before aggregation. The tool uses the stored events immediately to evaluate delivery conditions. Therefore, the marketer can register the delivery condition "show a coupon to users who viewed a product page three times in this session" without writing code. The tool evaluates delivery conditions while the user is using the site or app, so the engagement appears to the user at the moment the user meets the condition.

### Solving Problem 2: Storage and delivery common to the web and the app

In a web engagement tool, events from the web and the app are stored as the same behavior data, and engagements are delivered to the web and the app by the same mechanism. Therefore, the marketer can deliver engagements to both the web and the app by registering one campaign once. For users who logged in and whose user IDs are linked, the tool also counts the display frequency limit across the web and the app combined.

### Solving Problem 3: Setting a control group

In a web engagement tool, the marketer can assign a fixed percentage of users, for both web and app engagements, to a control group that does not see the engagement. The tool assigns each user at random to either the group that sees the engagement or the control group. The tool aggregates the metrics of both groups from the same behavior data over the same period, so background factors such as the season and changes in traffic sources affect both groups in the same way. Therefore, the marketer can read the difference in the metrics between the two groups as the effect of the campaign. KARTE also recommends setting a control group at a fixed percentage to measure the effect of engagements ([KARTE support site](https://support.karte.io/post/56iDXawY96B3xYfSqhzD7Q)).

## Conclusion

When an organization uses a web engagement tool, Problems 1 to 3 in Document 1 are resolved. Document 1 identified the cause of the problems as follows: the tool that collects behavior data and the tool that delivers engagements are separate, and the delivery tool is also split between the web and the app. With a web engagement tool, everything from storing events to delivering engagements happens inside one tool on both the web and the app.

## References

- IT Select editorial team (2026), "[\[Latest for 2026\] Comparison of recommended web engagement tools: improving visitor experience and conversions](https://www.itmedia.co.jp/itselect/web-customer-service/)", ITmedia
- KARTE support site, "[Notify visitors of the number of items left in their cart while they browse the site](https://support.karte.io/post/56iDXawY96B3xYfSqhzD7Q)", PLAID, Inc.

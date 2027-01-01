# 2. Web engagement tools

## Overview

The four problems in Document 1 arose because no mechanism records user behavior, shown engagements, and assignments to the compared groups per user in one place. Therefore, recording them in one place for both the web and the app, and delivering engagements and measuring their effectiveness based on these records, solves the four problems. A web engagement tool is a product that does this recording, delivery, and measurement in one. It has four roles: storing behavior data per user, delivery based on behavior data and attributes, delivering engagements, and measuring effectiveness. Behavior data includes the records of shown engagements in addition to what users did on the site or app.

Some commercial web engagement tools can also reach out to visitors through chat, in addition to showing popups ([IT Select editorial team, 2026](https://www.itmedia.co.jp/itselect/web-customer-service/)). The four problems in Document 1 can be solved without chat, so this set of documents does not cover chat.

## Solutions by problem

The following roles solve the four problems in Document 1.

| Problem | Roles that solve it |
| --- | --- |
| Problem 1: The behavior available for delivery conditions is limited | Storing behavior data per user, delivery based on behavior data and attributes |
| Problem 2: The web and the app use separate tools | Storing behavior data per user, delivery based on behavior data and attributes, delivering engagements |
| Problem 3: The web cannot control how often and how many engagements are shown | Storing behavior data per user, delivering engagements |
| Problem 4: The web has no mechanism to check effectiveness | Storing behavior data per user, measuring effectiveness |

### Solving Problem 1: Using stored behavior immediately in delivery conditions

A web engagement tool stores user events per user in order of occurrence, without aggregating them. It uses the stored events immediately to evaluate delivery conditions. Therefore, the marketer can register the delivery condition "show a coupon to users who viewed a product page three times in this session" without writing code. The tool evaluates delivery conditions while the user is using the site or app, so the engagement appears when the user meets the condition.

### Solving Problem 2: Storage and delivery common to the web and the app

A web engagement tool stores the behavior data of the web and the app in the same place, and delivers engagements to the web and the app through the same mechanism. Attributes of users, such as membership rank and language, can also be used as delivery conditions in the same way on the web and in the app. Therefore, when the marketer registers an engagement once, the tool delivers it to both the web and the app under the same conditions. For users who logged in and whose user IDs are linked, the marketer can use behavior in the app as a delivery condition on the web, or keep an engagement shown on the web from appearing in the app.

### Solving Problem 3: Deciding how often and how many engagements to show from the records of shown engagements

A web engagement tool also stores, as behavior data, which engagement it showed to which user and when. With these records, it can limit how many times it shows the same engagement to the same user. In addition, all engagements are registered in one tool, so even when the delivery conditions of several engagements are met at the same time, the tool can narrow them down to one. Therefore, even as the marketer adds engagements, they are less likely to get in the way of users.

### Solving Problem 4: Comparing with a group that does not see the engagement

In a web engagement tool, the marketer can assign a fixed percentage of users, for both web and app engagements, to a control group that does not see the engagement. The tool assigns each user at random to either the treatment group, which sees the engagement, or the control group. The tool aggregates the metrics of both groups from the same behavior data over the same period, so the season and changes in traffic sources affect both groups in the same way. However, the difference between the two groups also includes differences that arise by chance, so the tool also judges whether the difference is unlikely to arise by chance. When it is judged unlikely, the marketer can regard the difference as the effect of the engagement. KARTE also recommends setting a control group at a fixed percentage to measure the effect of engagements ([KARTE support site](https://support.karte.io/post/56iDXawY96B3xYfSqhzD7Q)).

## Structure of a web engagement tool

Figure 2 shows the workflow when an organization uses a web engagement tool. On both the web and the app, the web engagement tool does everything from storing behavior data to measuring effectiveness. The marketer registers engagements in the web engagement tool and checks their effectiveness. Engineers first install the web engagement tool on the site and app. After the installation, engineers have work to do only when adding a new display format and when passing attributes that only the site or app has to the web engagement tool.

![Figure 2: Workflow when using a web engagement tool](images/web-engagement-tools-2.svg)

Figure 2: Workflow when using a web engagement tool. Green text shows the problems in Document 1 that each role solves. The dashed lines show the work that engineers do first.

## References

- IT Select editorial team (2026), "[\[Latest for 2026\] Comparison of recommended web engagement tools: improving visitor experience and conversions](https://www.itmedia.co.jp/itselect/web-customer-service/)", ITmedia
- KARTE support site, "[Notify visitors of the number of items left in their cart while they browse the site](https://support.karte.io/post/56iDXawY96B3xYfSqhzD7Q)", PLAID, Inc.

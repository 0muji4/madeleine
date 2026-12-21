# DD: Comparing effectiveness

## Background

PRD: Comparing effectiveness requires the delivery server to accept, for each popup, the registration of the conversion event and the conversion window (R1). The website and the app send, as an event, the fact that a user in the control group matched the delivery conditions (R2). For the users who matched the delivery conditions within the last 2 months, the delivery server shows the conversion rates of the shown group and the control group (R3).

The event of R2 is popup_holdout, decided in DD: Control groups. popup_holdout and popup_impression are both sent at the time the popup would be shown, so the delivery server can count the users who sent these events, by the same criterion, as the users of each group who matched the delivery conditions.

Conversion events such as purchases arrive often, as a part of the events that the delivery server records. The marketer, by contrast, checks the conversion rates only when opening the results page. The question this DD answers is how the delivery server computes conversion rates without making the recording of events heavier.

## Overview

The delivery server shows conversion rates in this order:

1. The marketer enters, on the popup registration page, the conversion event name and the conversion window, as a number of days from 1 to 30.
2. When the marketer opens the results page of the popup, the delivery server reads the popup_impression and popup_holdout of that popup within 2 months of their occurrence from the recorded events and counts users per group (Q1).
3. For each user, the delivery server checks whether the conversion event occurred within the conversion window after that event, and computes the conversion rate of each group.

In the example of Table 1 of the PRD, the conversion rate of the shown group is 12.0% (480 of 4,000 users), and that of the control group is 10.0% (100 of 1,000 users). The delivery server shows the two conversion rates and their difference of +2.0 points.

Of this design, the decision with trade-offs between options is when to aggregate (Q1, R3). Instead of counting each time a conversion event is recorded, the delivery server computes from the recorded events each time the results page opens. In exchange for reading more each time the page opens, in proportion to the number of users who matched, the delivery server adds no load to recording events and can compute again as is when the marketer changes the conversion event.

## Q1 When to aggregate

A conversion event is an event that the marketer chooses, such as a purchase, and is often an event that the delivery server records frequently. The marketer can change the conversion event and the conversion window on the popup edit page.

### Chosen design: Compute from the recorded events each time the results page opens

When the marketer opens the results page, the delivery server reads the popup_impression and popup_holdout of that popup within 2 months of their occurrence and lists the users per group. For each user, the delivery server looks for one conversion event between the occurrence time of that event and the registered number of days after it, using the existing index per event name. The number of users for whom it finds one is the number of users who converted.

The delivery server keeps events within 2 months of their occurrence in PostgreSQL. The conversion window is at most 30 days, so all conversion events of the users who matched the delivery conditions within 2 months are in PostgreSQL.

In this design, the recording of events stays as it is, with no processing added for conversion rates. When the marketer changes the conversion event or the conversion window, the delivery server computes again with the new conversion event and conversion window the next time the page opens.

In exchange, each time the page opens, the delivery server looks up the index as many times as the number of users who matched the delivery conditions. The time to open the page grows in proportion to this number of users. When each user has about 11 events, the delivery server computes the results for the 5,000 users of Table 1 of the PRD in 36 ms, and for 10 times as many, 50,000 users, in 420 ms.

### Rejected alternative: Count the users per group each time a conversion event is recorded

The delivery server could, each time it records a conversion event, look for the popups whose delivery conditions the user matched within the conversion window, and add one to the number of users who converted in the group. In this design, the results page only reads the counted numbers, so it opens fast however many users there are.

However, in this design, the delivery server needs to look for the user's popup_impression and popup_holdout each time it records an event used as a conversion event. The results page opens as often as the marketer checks whether to continue or stop, far less often than conversion events arrive. Adding reads to recording events, which happens frequently, to make opening the page, which happens rarely, lighter puts the load in the wrong place. Also, when the marketer changes the conversion event or the conversion window, the counted numbers become unusable, and the delivery server needs to count again from the recorded events. That is, this design also needs the computation of the chosen design separately.

Therefore, this DD adopts the chosen design, which adds no load to recording events.

## Detailed design

### Registering conversion events

The delivery server adds input fields for the conversion event name and the number of days of the conversion window to the popup registration and edit pages. The conversion event is optional, and the results page of a popup without a conversion event shows only the number of users in each group. The results page of a popup whose control group ratio is 0% shows only the conversion rate of the shown group.

### Users counted

The delivery server groups popup_impression and popup_holdout per user by the periods decided in DD: Linking user IDs. If the period at the time of the event has a user ID, the delivery server counts the event as that user ID's user. Otherwise, it counts the event as the user of that visitor ID's period. If the same user has several popup_impression or popup_holdout events, the delivery server starts counting conversions from the earliest. The delivery server also looks for conversion events in all periods of the same user.

The delivery server also counts users whose conversion window has not passed yet. The conversion rate of these users can rise after the window passes. However, users are split into the two groups at random, so the share of users whose window has not passed is the same in both groups, and the difference is not biased.

The delivery server reads only the popup_impression and popup_holdout that occurred within 2 months of the time the results page is opened. PostgreSQL holds up to about one month of events older than 2 months, but by aligning the range read to 2 months, the delivery server keeps the results from changing depending on whether it has dropped a monthly table. Therefore, the delivery server also picks the earliest popup_impression or popup_holdout of the same user from within these 2 months.

### Results page

The delivery server adds a results page per popup to the operator pages and links it from the popup list. The results page shows, in the same form as Table 1 of the PRD, the users of each group who matched the delivery conditions, the users who converted and the conversion rate, followed by the difference in conversion rates. The delivery server adds to the events table an index for reading popup_impression and popup_holdout by popup ID.

## Out of scope

- Showing the daily trend of the conversion rates

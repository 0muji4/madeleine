# DD: Cross-session delivery conditions

## Background

PRD: Cross-session delivery conditions requires the delivery server to accept, for each behavior condition, the registration of "this session" or "past N days" as the period over which it counts (R1). The past N days run from N×24 hours before the time of evaluation, and N is an integer from 1 to 30. In addition, the delivery server records events that arrive from the same browser after 30 days as events of the same user as before (N1). The requirement set by PRD: In-session delivery conditions, that the website shows the popup within 1 second after the user meets the behavior conditions, also applies to past N days conditions.

At each evaluation, the delivery server counts from the recorded events within the range from the start of the session to the triggering event. In doing so, the delivery server sets an upper limit on the number of events it reads in one evaluation. For past N days conditions, the counted range widens from the session to up to 30 days.

The question this DD answers is how to count the past N days while keeping the display within 1 second after the user meets the conditions.

## Overview

The delivery server and the SDK show a popup with past N days conditions in the following order.

1. The marketer chooses, for each behavior condition, "this session" or "past N days" as the period over which it counts. The delivery server stores the period together with the behavior condition.
2. When the delivery server evaluates in response to a triggering event, it determines the counted range for each condition. The range of a "this session" condition runs from the start of the session to the triggering event. The range of a "past N days" condition runs from N×24 hours before the occurrence time of the triggering event to the triggering event.
3. The delivery server counts in the same way as for "this session" conditions, changing only the start of the range (Q1). For event name conditions, the delivery server reads the matching events from newest to oldest and stops reading when the count reaches the count in the condition. For page view conditions, the delivery server reads up to 10,000 page views from newest to oldest and counts them.
4. The response and display after the evaluation, and the time at which the SDK sends events, are the same as in-session delivery conditions.

In this architecture, the following one point involves a trade-off between options and requires a decision.

- How to count the past N days (Q1, R1): The processing that records events stays as it is; in exchange, for page view conditions, the delivery server does not count the older page views of visitors with more than 10,000 page views in N days.

## Q1 How to count the past N days

R1 delimits the past N days by time, not by calendar day, and sets N to at most 30. In addition, the delivery server must finish the evaluation in a short time so that the website can show the popup within 1 second after the user meets the behavior conditions. Therefore, at each evaluation, the delivery server must compute the counts from up to 30×24 hours before the time of evaluation in a time well below 1 second.

### Chosen design: Count from the recorded events at each evaluation

At each evaluation, the delivery server counts from the recorded events within the range from N×24 hours before the occurrence time of the triggering event to the triggering event. The way of counting is the same as for "this session" conditions, and only the start of the range differs. The processing that records events stays as it is.

For event name conditions, the delivery server uses the index that includes the event name to read the events with the event name in the condition from newest to oldest, and stops reading when the count reaches the count in the condition. Therefore, even if the range widens to 30 days, the number of events read stays at or below the count in the condition.

For page view conditions, the delivery server reads up to 10,000 page views in the range from newest to oldest and counts those that match the path in the condition. A visitor who has 100 events a day for 30 days has 3,000 events. 100 events a day is more than three times the 30 events per user per day that PRD: Recording events used for its estimate. On a delivery server that has recorded 1.5 million events, measurements for a visitor who generated 3,000 events in the past 30 days, of which 2,100 are page views, show that the evaluation of a page view condition finishes in 1.2 ms at the median, and the evaluation of an event name condition finishes in 0.1 ms at the median.

With this method, for visitors with more than 10,000 page views in N days, the delivery server does not count the page views older than the newest 10,000. 10,000 page views correspond to about 330 page views every day over 30 days. This number is about 5 times the 70 page views a day of the visitor above, and a person is unlikely to keep it up.

### Rejected alternative: Aggregate counts at each recording

Another possible method is for the delivery server, each time it records an event, to add the count per visitor and event name to an aggregation table for each unit of time. With this method, the evaluation only needs to read a few rows of the aggregation table, and the delivery server can count for visitors with any number of page views.

However, R1 delimits the past N days by time, so with daily aggregation, the delivery server cannot tell up to what time of day to count events on the days at the edges of the period. Even with hourly aggregation, the delivery server cannot count the hour at each edge exactly, and one visitor and event name take 720 rows over 30 days. Furthermore, page view conditions count by prefix match on the path, so the aggregation table also needs rows for each path. This aggregation runs at each recording, and according to PRD: Recording events, recording at peak is about 1,000 events per second. The page views that the chosen design does not count are limited to visitors whose behavior is unlikely for human actions. Both methods keep the display within 1 second, so this DD adopts the chosen design, which keeps the frequent recording light.

## Detailed design

### Storing the period

The delivery server stores the period over which it counts by adding it to the behavior condition row. A row without a period value is a "this session" condition, and a row with a value is a "past N days" condition with that value as N. Behavior conditions registered before this change have no value, so the delivery server evaluates them as "this session" conditions. N is at least 1 and at most 30.

### Evaluation

As with in-session delivery conditions, the delivery server evaluates using each page view and each event whose event name is used in behavior conditions as a trigger. The time of evaluation is the occurrence time of the triggering event. For each condition, the delivery server counts the events in the following range.

1. A "this session" condition counts the events from the start of the session to the triggering event.
2. A "past N days" condition counts the events from N×24 hours before the occurrence time of the triggering event to the triggering event. This range also includes the events in this session.

The delivery server determines the start of the session only when the candidates include a "this session" condition. Even when the ranges of the candidates' page view conditions differ, the delivery server reads page views only once, from the earliest start among those ranges, and counts each condition with the page views that fall within that condition's range.

### When to send events

The delivery server also includes the event names used in past N days conditions in condition\_event\_names in the response. For example, the condition "add\_to\_cart at least 1 time in the past 1 day" is also met at the moment the user adds a product to the cart in this session. Therefore, the SDK also sends this add\_to\_cart without batching.

### Operator pages

The delivery server adds an input for the number of days to the behavior condition rows. The marketer selects "this session" by leaving the number of days empty, and selects "past N days" by entering a number of days from 1 to 30. The list page shows past N days conditions as sentences such as "add\_to\_cart at least 1 time in the past 1 day".

### Identifying users who visit after 30 days

The delivery server writes the visitor ID with an expiration of about 400 days through Set-Cookie in the response, and extends the expiration each time it accepts events. The delivery server writes this cookie on the same origin as the website, so even in Safari, the 7-day limit does not apply as long as the IP address of the response matches that of the page (DD: Collecting events). A Safari user receives a new visitor ID when the IP address of the last response did not match and the user then returns after 8 days or more, but N1 excludes this case. In addition, the delivery server keeps events within 2 months of their occurrence in PostgreSQL, so it can count events from 30 days ago. Therefore, the product meets N1 without adding a new mechanism.

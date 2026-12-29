# DD: Delivery conditions on first-use time

## Background

PRD: Delivery conditions on first-use time requires the delivery server to accept the registration of conditions on the first-use time in the audience (R1). The website and the app show the popup at the moment the user matches when behavior conditions chose the user, and 5 seconds after opening the page or the screen otherwise (R2). The first-use time is the occurrence time of the earliest event among the events of that user that the delivery server recorded. In addition, the delivery server keeps first-use times with no time limit (N1).

The delivery server keeps recorded events in monthly tables by occurrence time, and drops the tables of months that are more than 2 months old. Therefore, the delivery server cannot read from PostgreSQL the earliest event of a user who started more than 2 months ago. On the other hand, the decision of which popup to show happens on every page view, and the delivery server must show the popup within 1 second of the behavior conditions being met.

The question this DD answers is where and how the delivery server should keep first-use times so that they survive the deletion of events and can be read quickly on every decision.

## Overview

The delivery server checks the first-use time condition in the following order.

1. On the popup registration page, the marketer adds a row with a condition on the first-use time to the audience, chooses a comparison, and enters a time or a number of days.
2. When the delivery server records events, it stores the first-use time of the visitor ID in a table separate from the events table (Q1). The delivery server adds a row for a new visitor ID, and rewrites the row only when an event arrives that occurred earlier than the stored time.
3. When the delivery server decides which popup to show, it finds the user's first-use time from this table and the periods of the visitor ID, and checks, together with the behavior conditions, whether the user matches the audience of each popup.

In this design, the following point involves a trade-off between alternatives and requires a decision.

- How to keep first-use times (Q1, R1, N1): The delivery server keeps first-use times even after it deletes events. In exchange, it looks up the table of first-use times of visitor IDs once each time it records events.

## Q1 How to keep first-use times

Under N1, the delivery server must also keep the first-use times of users who started more than 2 months ago. Under R1, the delivery server must read the user's first-use time each time it decides which popup to show. In addition, resent events arrive up to 11 minutes after their occurrence, so the event that the delivery server received first is not always the earliest event of that user.

### Chosen design: Store the first-use time of each visitor ID in a table separate from the events

The delivery server keeps a table that holds the visitor ID and the first-use time, separate from the events table. The primary key is the visitor ID. When the delivery server records the events of a request, it updates this table with the earliest occurrence time in that request as follows.

1. If there is no row for that visitor ID, the delivery server adds a row.
2. If there is a row and the stored time is later, the delivery server rewrites the stored time.
3. Otherwise, the delivery server does not rewrite the table.

The delivery server does not delete the rows of this table, so the first-use times remain even after it drops a monthly table (N1). When the delivery server decides which popup to show, it reads the first-use time with one lookup of the primary key index.

Most requests carry only events of a visitor ID that already has a row, which occurred later than the stored time. For these requests, the delivery server only looks up the primary key index to confirm that the row exists, and does not rewrite the row. With ON CONFLICT DO NOTHING, an INSERT in PostgreSQL ends without writing anything when a row with the same primary key exists ([PostgreSQL](https://www.postgresql.org/docs/current/sql-insert.html)). The table has as many rows as there are visitor IDs, and each row holds only the visitor ID and a time.

### Rejected alternative: Find the earliest occurrence time from the recorded events on every decision

Another option is for the delivery server, each time it decides which popup to show, to read only the earliest event of that visitor ID through the index on visitor ID and occurrence time. With this method, the delivery server keeps no new table, and the process that records events stays the same.

However, the delivery server drops events more than 2 months old together with their monthly table. The earliest event of a user who started in June 2026 is deleted in or after September 2026, and that user's first-use time changes to the time of the oldest remaining event. Therefore, this user no longer matches a condition that targets long-time users, such as "before 2026-10-01", which violates N1.

### Rejected alternative: Store first-use times from a monthly table before dropping it

Another option is for the delivery server, before it drops a monthly table, to store in a table the earliest occurrence time of each visitor ID that has events in that table. At decision time, the delivery server uses the earlier of this table and the earliest event remaining in PostgreSQL as the first-use time. With this method, the process that records events stays the same.

However, with this method, the delivery server looks up two places, the table and the index of the events, on every decision. The decision happens on every page view and every event of a behavior condition, and must fit within showing the popup in 1 second. In addition, the correctness of first-use times depends on the process that drops monthly tables. In the chosen design, the delivery server looks up the table once each time it records events; in exchange, the decision takes one lookup, and the drop process has nothing to do with first-use times. Therefore, we choose the chosen design.

## Detailed design

### First-use time of a user logged in with a user ID

The delivery server finds the first-use time from all periods in the counting scope decided in DD: Linking user IDs. The periods include the first period of a visitor ID and periods that started with a logout or a login with another user ID. The earliest event of the first period is the first-use time of that visitor ID. The earliest event of any other period is the event that started that period, and its occurrence time is in the linking table as the start of the period. For each period in the scope, the delivery server takes the first-use time of the visitor ID if it is the first period, and the start of the period otherwise, and uses the earliest of them as the user's first-use time.

For example, in Table 1 of DD: Linking user IDs, the first-use time of u-1001 is the earlier of the first-use times of v-7f3a and v-5e21. The first-use time of the family member who uses v-7f3a after 12-22 09:00 is the time of the logout, 12-22 09:00.

### Check

For each request, the delivery server finds the user's first-use time once and compares it with the rows on the first-use time in the audiences as follows, by comparison.

1. A row with "at or after" is met when the first-use time is the same as or later than the registered time. A row with "before" is met when the first-use time is earlier than the registered time.
2. A row with "N days or more since" is met when the time from the first-use time to the occurrence time of the triggering event is N × 24 hours or more. A row with "less than N days since" is met when that time is less than N × 24 hours.

Rows on the first-use time and rows of behavior conditions can be in the same group. Therefore, the delivery server chooses candidates with a query that checks the target page, the delivery period, and whether the popup was already shown, and then evaluates the audience of each candidate. Within one group, the delivery server checks the rows on the first-use time first, and when one of them is not met, it does not count the events of the behavior conditions of that group. A row on the first-use time needs only a comparison of times, while a row of a behavior condition needs recorded events to be read.

The delivery server evaluates a group without behavior conditions only when a page view or a screen view is the trigger. If it also evaluated such a group on custom events, it would choose the same popup again on every event for a user who is known to match since the page opened. When the shared conditions have a behavior condition, the delivery server treats every group as having one.

The delivery server sets delay\_ms of the response to 0 when the group that the user matched or the shared conditions have a behavior condition, and to 5,000 when neither has one (R2). When the user matches two or more groups, it sets 0 if any of them has a behavior condition. When the same popup arrives in a decision whose delay\_ms is 0 while the SDK is waiting for the display after 5 seconds, the SDK shows it immediately and cancels the display after 5 seconds.

The delivery server records the events of the request and updates the table of first-use times before it decides which popup to show. Therefore, even on the page view of a user who visits for the first time, the delivery server can check the condition with the occurrence time of that page view as the first-use time.

### Registration page

In the input fields of the audience, the delivery server lets the marketer also choose the first-use time as the kind of a row. The marketer chooses "at or after", "before", "N days or more since", or "less than N days since", and enters a time in the same format as the delivery period for the first two, or a number of days for the last two. The delivery server checks that the number of days is an integer of 1 or more. When one group or the shared conditions have both an "at or after" row and a "before" row, or both an "N days or more since" row and a "less than N days since" row, the delivery server also checks that there is a first-use time that meets both.

### Records at the time this feature is added

When the delivery server adds the table of first-use times, it finds the earliest occurrence time of each visitor ID from the events that remain in PostgreSQL and writes them. It does not read events that remain only in the exported files, so the first-use time of users who have used the service since before then is the occurrence time of the oldest event that remains in PostgreSQL.

## Out of scope

- Finding first-use times again from the events in the exported files

## References

- PostgreSQL, "[INSERT](https://www.postgresql.org/docs/current/sql-insert.html)", PostgreSQL Documentation

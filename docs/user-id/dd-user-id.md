# DD: Linking user IDs

## Background

PRD: Linking user IDs requires the delivery server to accept links between visitor IDs and user IDs (R1), and to record the events of all visitor IDs linked to the same user ID, including the events before the link, as the events of one user (R2). In addition, the delivery server records events that arrive after a logout, or after a login with a different user ID, as the events of a different user from before (R3). It also shows the events of the user with a specified user ID, in all browsers combined (R4), and narrows the list to the users with a specified visitor ID or user ID (R5).

The current delivery server computes the occurrences in behavior conditions and the session start from the events of a single visitor ID, and whether a popup has already been shown from the rows of a single visitor ID in the table of shown popups. To meet R2, the delivery server needs to count the records of multiple visitor IDs together. On the other hand, to meet R3, the delivery server needs to split the records of a single visitor ID at the time of a logout or of a login with a different user ID and count them separately. That is, the unit that the delivery server counts changes from a visitor ID to a set of periods that divide the records of visitor IDs by time.

The question that this DD answers is how the delivery server learns when the login state of each visitor ID changed, and how it stores that information so that it can count and show events from each user's set of periods.

## Overview

The delivery server counts the events of each user, and shows them to the marketer, as follows.

1. Each time a page loads, the website passes the user ID of the logged-in member to the SDK. The SDK sends each event with the user ID at the time the event occurred (Q1).
2. When the delivery server records events, it divides the events of a visitor ID into periods at the time of a logout and at the time of a login with a different user ID. The delivery server stores each period and its user ID as a link (Q2). A logged-in period also includes the events in that period that occurred before the login.
3. When the delivery server decides on a popup, it finds the user ID of the latest period of the visitor ID. The delivery server computes the occurrences in behavior conditions and the session start from the events of all periods of that user ID, and whether the popup has already been shown from the rows of all periods in the table of shown popups. If the latest period is a period without a login, the delivery server computes them only from the records of that period.
4. When the marketer specifies a user ID, the delivery server shows the events of all periods of that user ID, merged from the newest.

Table 1 shows the links when, after the example in Table 2 of the PRD, the member logs out on the PC at 12-22 09:00.

| Visitor ID | Period | User ID |
| --- | --- | --- |
| v-7f3a | From the first event to 12-22 09:00 | u-1001 |
| v-7f3a | From 12-22 09:00 | None |
| v-5e21 | From the first event | u-1001 |

The period of v-5e21 starts from the first event, so the delivery server also counts the page view at 10:00, before the login at 12-21 10:02, as an event of u-1001. The events that occur in v-7f3a after 12-22 09:00 are events of a period without a login, so the delivery server does not count them as events of u-1001. Even if a family member adds a product to the cart on this PC, the behavior conditions of u-1001 do not change.

In this design, the following two points have trade-offs between the alternatives and require decisions.

- How to pass the user ID (Q1, R3): Instead of notifying the delivery server only at login and logout, the SDK attaches the user ID to every event. Events become larger by the size of the user ID; in exchange, the delivery server learns of a logout even if the website does not report it.
- Storing links (Q2, R2, R3): Instead of writing the user ID into the recorded events, the delivery server stores the periods and user IDs in a separate table. The delivery server looks up events per period when it counts; in exchange, writes to the events table remain append-only.

## Q1 How to pass the user ID

By R3, the delivery server needs to know when the login state of each visitor ID changed. The login state changes not only when the member presses the logout button but also when the login expires. The website's server determines that the login has expired, so the website's JavaScript does not necessarily run in the browser at that time.

### Chosen design: Attach the current user ID to each event

Each time a page loads, the website passes the user ID of the logged-in member to init. On pages where the user is not logged in, the website does not pass a user ID. For websites whose login state changes without reloading the page, the SDK also provides a function that changes the user ID. The SDK holds the user ID only in the memory of the page, and when it creates each event, it attaches the user ID at that time to the event.

The website's server checks the login state each time it returns a page. Therefore, on pages after the login has expired, the website does not pass a user ID, and the events on those pages have no user ID. The delivery server learns of the logout when an event without a user ID arrives.

With this method, every event has a user ID, so each event becomes larger by the length of the user ID. In addition, the website needs to pass the user ID to init on every page while the user is logged in.

### Rejected alternative: Notify only at login and logout

Another possible method is for the SDK to store the user ID that it receives at login in the browser and for the website to clear it at logout. Segment's Analytics.js stores the user ID that it receives through identify in a cookie, and the website calls reset at logout. With this method, the website needs to call the SDK in only two places: login and logout.

However, when the login expires, the website's JavaScript does not necessarily call the logout function, and the user ID stored in the browser remains. Mixpanel also recommends calling reset not only at logout but also when the login expires. If the user ID remains, on a PC that a family shares, the delivery server records the next person's events as the events of the previous member, which violates R3.

For these reasons, this DD adopts the chosen design, in which the delivery server learns of a logout even if the website does not report it.

## Q2 Storing links

By Q1, the delivery server receives the user ID at the time each event occurred. However, the events before a login have no user ID. R2 requires the delivery server to count these events as events of the user who logs in afterwards, so the delivery server needs to redetermine which user the earlier events belong to when a login event arrives. In addition, the delivery server only appends to the events table, so the events are ordered roughly by occurrence time. The startup read in DD: Live view uses a BRIN index and therefore relies on this order.

### Chosen design: Store periods and user IDs in a link table

The delivery server divides the events of a visitor ID into periods at the time of a logout and at the time of a login with a different user ID. The delivery server stores the visitor ID, start, end, and user ID of each period in the link table. The delivery server leaves the user ID of a period without a login empty. When a login event arrives during a period without a login, the delivery server rewrites only the user ID of that period's row. This rewrite alone makes the events of that period before the login the events of that user.

When the delivery server counts, it reads the periods of the user ID from the link table and looks up the existing indexes of the events table by the visitor ID and time range of each period. The delivery server combines the queries for all periods into one SQL statement. When the delivery server counts add\_to\_cart over the past 30 days for a user whose events are split into 30 periods, this query takes 0.4 ms. With one period, it takes 0.2 ms.

With this method, each time the delivery server records an event, it needs to read the latest period of that visitor ID and check whether the login state changed. Reading the latest period of one visitor ID from 1 million periods takes 0.03 ms.

### Rejected alternative: Write the user ID into the recorded events

Another possible method is to add a user ID column and an index on it to the events table and write the user ID of each event. When a login event arrives, the delivery server writes the user ID back into the events of that period before the login. With this method, when the delivery server counts, it needs to look up the user ID index only once instead of once per period.

However, writing back updates the rows of the recorded events. PostgreSQL writes the new version of an updated row to a free page of the table, so the events are no longer ordered by occurrence time, and the assumption of the startup read breaks. The number of events to write back depends on the number of events that occurred in that browser before the login, and it has no upper bound. Furthermore, the user ID index adds load to the recording of every event. When the delivery server records 200,000 events in batches of 20 into a table with the existing 3 indexes and the BRIN index, adding the user ID index increases the time by 15% to 28%.

For these reasons, this DD adopts the chosen design, which keeps the events table append-only and does not increase the recording load.

## Detailed design

### Event format

The SDK sends the Event decided in DD: Collecting events with an added user ID field. For events that occur while no one is logged in, the SDK leaves this field empty. The delivery server does not record the received user ID in the events table, and records it in the periods of the link table instead (Q2).

```proto
message Event {
  // The fields from event_id to occurred_at_ms (1 to 5) do not change
  string user_id = 6;  // User ID of the member who was logged in when the event occurred
}
```

### How the delivery server divides periods

The delivery server compares the events in a request, in order of occurrence time, with the latest period of the visitor ID.

1. If the period has no user ID and the event has a user ID, the delivery server sets the user ID of the period to the user ID of the event. This is a login.
2. If the period has a user ID and the user ID of the event is empty or a different value, the delivery server ends the period at the occurrence time of the event and starts a new period with the user ID of the event. This is a logout or a login with a different user ID.
3. For any other event, the delivery server does not change the period.

All events of a visitor ID that has no link row yet belong to one period without a login. This period starts before the first event of that visitor ID.

Resent events arrive up to 11 minutes after their occurrence. An event that occurred before the start of the latest period belongs to a period that has already ended, so the delivery server does not use that event to decide whether to change the period. The delivery server counts that event as an event of the user of the period that contains its occurrence time.

Requests from multiple tabs with the same visitor ID can arrive at the same time. If two requests read the same latest period and divide it separately, the periods overlap. Therefore, the delivery server updates the periods of the same visitor ID one at a time.

### Counting scope

After the delivery server divides the periods again with the events in the request, it finds the latest period of the visitor ID. The popup is shown to the person who uses that browser at the time the delivery server accepts the request, so the delivery server determines the counting scope by the latest period, not by the occurrence time of the triggering event. If the latest period has a user ID, the delivery server uses all periods of that user ID as the counting scope. If the latest period has no user ID, the delivery server uses only that period as the counting scope. The delivery server also counts a period without a login as a different user from the period before the logout, so the delivery server meets R3.

The delivery server computes the occurrences in behavior conditions, page view conditions, and whether the popup has already been shown, all from this scope. The upper limit of 10,000 page views read in one evaluation, which DD: In-session delivery conditions decided, applies to the whole scope.

The delivery server finds whether the popup has already been shown by checking, for each period in the scope, whether the rows of that period's visitor ID in the table of shown popups include one whose time of display falls in that period. Therefore, the delivery server widens the index of the table of shown popups to the combination of visitor ID, popup ID, and time of display. For example, suppose u-1001 in Table 1 saw the coupon popup on v-7f3a, and a family member opens the same page on the same computer after 12-22 09:00. The time of display does not fall in the period without a login, so the delivery server also shows that popup to the family member.

### Session boundaries

The delivery server also computes the session start from the timeline that combines the events of all periods in the counting scope. The problem that the PRD solves is users who switch devices while they continue to consider a purchase. If the delivery server divided sessions per browser, a user who adds a product to the cart on a PC and continues browsing on a smartphone 10 minutes later would be in separate sessions. This user continues considering the purchase without a 30-minute gap, so the delivery server counts the operations on the two devices as one session.

### List of users

In the list on the operator pages, the delivery server shows one visitor ID per row, with the user ID of the user who used it. A visitor ID that multiple users used has one row per user (R4).

The delivery server finds the number of events and the occurrence time of the last event from the events that occurred, in the periods in which the user used the visitor ID, within the dates that the marketer specified. The delivery server builds one page of the list in the following order.

1. It reads 100 visitor IDs that have events within the specified dates, in visitor ID order, from the existing index of the events table, as decided in DD: Retaining and viewing events.
2. It reads the periods of these visitor IDs from the link table and makes one row per user. The rows of these 100 visitor IDs are one page.

In a local environment with 1.5 million events from 10,000 visitor IDs in one month and 1 million periods, building one page of the list for one week takes about 4 ms.

When the marketer specifies an ID, the delivery server reads only the visitor IDs that match it in step 1 (R5). For a visitor ID, that is the visitor ID itself. For a user ID, the delivery server finds the visitor IDs in the link table, and keeps those that have events in the periods of that user. When the marketer specifies both IDs, the delivery server shows the user that matches both. In the same environment, building the narrowed list for one week takes less than 1 ms, even for a user ID with 30 visitor IDs.

If no event within 2 months has the specified visitor ID, or if the specified user ID has no period, the delivery server shows so below the input of that ID. If the user exists but has no events within the specified dates, it shows in the list that there are no events. This distinction lets the marketer tell a mistyped ID from a user who did not use the website within those dates.

### Events of a user

When the marketer chooses a user ID from the list, the delivery server shows the page with the events of that user.

For each period of this user, the delivery server looks up the existing index of the events table by visitor ID and time range, and reads the events within 2 months of their occurrence from the newest. The delivery server merges the events of all periods and shows them 100 at a time from the newest, each with its visitor ID. In a local environment with 1 million periods and 1.5 million events, this query takes about 1 ms for a user with one period and about 6 ms for a user whose events are split into 30 periods.

When the marketer chooses a visitor ID from the list, the delivery server shows the events of that visitor ID, as decided in DD: Retaining and viewing events. To each event, it adds the user ID of the period that contains the occurrence time.

### Handling user IDs

The delivery server uses the user ID that the website passes without verifying it. What a person who passes a fake user ID can see is the popups that match another member's behavior, and the person can see the same popups by performing that behavior themselves. The response of the delivery server to the SDK contains only the popups to show and does not contain the events of other members. If a person increases another member's counts with a fake user ID, the popups that the delivery server shows to that member change. Events with the fake user ID also mix into that member's events on the operator pages. However, to do so, the person needs to know that member's user ID.

If the delivery server accepted only user IDs that the website's server signed with a key, the delivery server could prevent fake user IDs. To do so, every website that embeds the SDK would need to create signatures on its own server and manage the key. This burden is not worth the damage that it prevents, so the delivery server does not require signatures. Instead, [the README of the SDKs](../../sdk/README.md) asks websites to use a hard-to-guess per-member ID as the user ID.

## Out of scope

- Counting the active users in live view per user ID

## References

- Segment, "[Managing identity in Analytics.js](https://www.twilio.com/docs/segment/connections/sources/catalog/libraries/website/javascript/identity)", Twilio Docs
- Segment, "[Best Practices for Identifying Users](https://www.twilio.com/docs/segment/connections/spec/best-practices-identify)", Twilio Docs
- Mixpanel, "[Identifying Users (Simplified)](https://docs.mixpanel.com/docs/tracking-methods/id-management/identifying-users-simplified)", Mixpanel Docs

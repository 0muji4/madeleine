# DD: Live view

## Background

PRD: Live view requires the delivery server to show in live view, from the events of the last 30 minutes, the number of active users and its per-minute trend (R1), the number of active users per page that each user is currently on (R2), and the number of events per event name (R3). The delivery server reflects each event in the live view numbers within 10 seconds of the event's occurrence (N1). The 10 seconds consist of up to 5 seconds from occurrence to recording and the 5-second interval at which the live view numbers are updated. In addition, while the marketer has live view open, the delivery server records each event within 5 seconds of its occurrence, including at peak times when 1,000 events arrive per second (N2). If 1,000 events per second continue for 30 minutes, the events to aggregate amount to 1.8 million.

The delivery server records events in PostgreSQL. If the delivery server computes the live view numbers from the recorded events, PostgreSQL aggregates 1.8 million events every 5 seconds in parallel with recording 1,000 events per second at peak.

The question that this DD answers is where and when to aggregate the events of the last 30 minutes so that the delivery server achieves both the 5-second updates of the numbers and the recording at peak.

## Overview

The delivery server computes the live view numbers in the following order.

1. Each time the delivery server records events, it adds the newly recorded events to an aggregate that it holds in its own memory (Q1).
2. When the marketer opens the live view page, the delivery server computes the R1 to R3 numbers from the in-memory aggregate and returns them as HTML. The page reloads itself every 5 seconds.
3. When the delivery server starts, it reads the events of the last 30 minutes from PostgreSQL and rebuilds the aggregate before it starts accepting events.

In this design, the following one point has trade-offs between the alternatives and requires a decision.

- How to aggregate the last 30 minutes (Q1, N1, N2): Instead of querying PostgreSQL each time live view is displayed, the delivery server holds the aggregate in memory and rebuilds it at each startup. This method assumes a setup in which a single delivery server accepts all events.

## Q1 How to aggregate the last 30 minutes

By N1 and N2, while the marketer has live view open, the delivery server needs to prepare the result of aggregating up to 1.8 million events every 5 seconds while it records each event within 5 seconds of its occurrence.

### Chosen design: Add events to an in-memory aggregate each time they are recorded

Each time the delivery server records events, it adds the newly recorded events to the in-memory aggregate. The aggregate holds the following two things.

1. For each visitor: the occurrence time of the last event, the minutes in the last 30 minutes in which events occurred, and the page of the last page view and its occurrence time
2. For each event name: the number of events per minute over the last 30 minutes

The delivery server derives the live view numbers from this aggregate as follows. For R1, the number of active users in the last 30 minutes is the number of visitors in the aggregate, and the per-minute number of active users is the number of visitors for whom an event occurred in that minute. The R2 numbers are the numbers of visitors grouped by the page of their last page view, and the R3 numbers are the sums of the 30 per-minute counts for each event name. So that the R1 number equals the number of visitors in the aggregate, the delivery server removes from the aggregate, every minute, the visitors for whom no event occurred in the last 30 minutes. Therefore, the size of the aggregate is proportional to the number of active users.

We measured a case in which 100,000 visitors each triggered 18 events, making up the 1.8 million events of 1,000 events per second over 30 minutes. In this case, adding one event to the aggregate takes 0.6 microseconds. Even when the delivery server adds 1,000 events per second, this processing uses less than 0.1% of the time of one CPU core. Computing the R1 to R3 numbers from the aggregate takes 53 ms at the median, and the aggregate uses about 60 MB of memory, including the visitor IDs.

With this method, the aggregate exists only in the memory of the delivery server process. Therefore, the delivery server rebuilds the aggregate from the recorded events at each startup (Detailed design). In addition, this method depends on there being a single delivery server. If the delivery server runs on multiple machines, each machine aggregates only the events that it accepted itself. The delivery server runs on a single server that the organization provides and accepts all events, so this assumption holds.

### Rejected alternative: Query and aggregate the recorded events each time live view is displayed

Another possible method is for the delivery server to query and aggregate the events of the last 30 minutes in PostgreSQL each time it displays live view. Umami records events in a database such as PostgreSQL, and its realtime screen calls an API every few seconds that returns numbers from the recorded events. With this method, the delivery server holds no state for the aggregation, so it needs no rebuild at startup and can show the same numbers even on multiple machines.

However, we measured a table that holds 1.8 million events in the last 30 minutes, with a B-tree index on the occurrence time as the most favorable condition for the queries. Even in this case, PostgreSQL takes a total of 4.4 seconds per display for the queries that compute the R1 to R3 numbers. Live view is displayed every 5 seconds, so while the marketer has live view open, PostgreSQL uses about 90% of the time of one CPU core for this aggregation. Even if the delivery server aggregates only once every 5 seconds instead of at each display and shares the result among marketers, PostgreSQL keeps using this approximately 90%. This aggregation runs on the same server as PostgreSQL, which records 1,000 events per second at peak, so the aggregation delays recording and violates N2.

For these reasons, this DD adopts the chosen design, which meets the 5-second updates without delaying recording at peak.

## Detailed design

### Events added to the aggregate

The delivery server adds to the aggregate only the events that it newly recorded in PostgreSQL. The SDK resends events for which it did not receive a response, and the delivery server records an event with the same event ID only once. Therefore, the delivery server receives the IDs of the newly recorded events from the SQL statement that records the events. The delivery server adds the events with the received IDs to the aggregate after the recording is committed.

### Occurrence time and minute boundaries

The delivery server assigns events to minutes by the occurrence time that it corrected when it accepted the events. Resent events arrive up to 11 minutes after their occurrence, so the delivery server adds such an event to the minute of its occurrence time, not to the minute in which it arrived. The delivery server does not add events whose occurrence time is more than 30 minutes ago to the aggregate. Likewise, so that an old page view that arrives late does not replace the current page, the delivery server uses the page of the page view with the latest occurrence time as the visitor's current page.

### Distinguishing pages

The delivery server distinguishes pages by the path that it obtains from the page view URL by removing the query parameters and the fragment and decoding the percent-encoding. This form is the same as the form in which the delivery server compares paths when it matches the page in a delivery condition. Therefore, the marketer can enter a path shown in live view as is as the page in a delivery condition.

### Live view page

The delivery server returns the live view page, like the other operator pages, as HTML that does not use JavaScript. Because the page does not use JavaScript, the page reloads itself every 5 seconds with the meta refresh tag. The delivery server adds an event to the aggregate when it records the event, so the event appears in the numbers at the reload within 5 seconds of recording. Therefore, the time from an event's occurrence until it appears in the numbers stays within 10 seconds, including up to 5 seconds until recording, and the delivery server meets N1.

### Rebuild at startup

When the delivery server starts, it reads the events whose occurrence time is within the last 30 minutes from PostgreSQL and rebuilds the aggregate. Every index on the events table starts with the visitor ID, so when PostgreSQL reads events by a range of occurrence time, it reads the entire table. Therefore, the delivery server adds a BRIN index on the occurrence time to the events table. A BRIN index holds only the minimum and maximum occurrence time for each range of consecutive pages of the table. Events are recorded roughly in order of occurrence time, so PostgreSQL uses the BRIN index to read only the page ranges that contain the events of the last 30 minutes.

When PostgreSQL reads the 1.8 million events of the last 30 minutes from a table that holds 10 million events (1.3 GB), the read that uses the BRIN index takes 0.3 seconds, and the read of the entire table takes 1.0 seconds. The time to read the entire table is proportional to the size of the table. Under the estimate in PRD: Recording events (1 million users per day, 30 events per user per day), the table for one month holds 900 million events, so without the BRIN index, the read at each startup takes more than 90 seconds. On the other hand, when the delivery server records 200,000 events in batches of 20 into a table with the existing 3 indexes, adding the BRIN index changes the time from 1.72 seconds to 1.79 seconds, an increase of about 4%.

With the BRIN index, the rebuild finishes in about 1.2 seconds: 0.3 seconds for the read and 0.9 seconds to add the 1.8 million read events to the aggregate. The delivery server starts accepting events after it finishes the rebuild. The delivery server starts accepting events afterwards because if the read overlapped with adding the events recorded during the read, the delivery server would count the same event twice or miss it.

## References

- Umami, "[Get Realtime Data](https://www.mintlify.com/umami-software/umami/api/realtime/get-realtime)", Umami documentation

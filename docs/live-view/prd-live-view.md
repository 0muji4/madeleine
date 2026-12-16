# PRD: Live view

## Background

The marketer uses delivery conditions based on behavior to decide which users see a message. For example, the marketer shows a coupon to users who are viewing `/cart` and trigger `add_to_cart`. If only a few users match this condition, the message is rarely shown. Therefore, before creating a delivery condition, the marketer needs to estimate roughly how many users match that condition.

Currently, the marketer cannot estimate this number. In this product, the marketer selects users one at a time and views that user's events, so on a site with thousands of simultaneous users, the marketer cannot count them all. The GA4 Realtime report shows the number of active users in the last 30 minutes, views per page, and event counts per event name ([Google](https://support.google.com/analytics/answer/9271392?hl=ja)). However, GA4's numbers are based on the events sent to GA4. Therefore, when a website sends a custom event to only one of the two, or when event names differ between the two, GA4's numbers do not necessarily match the number of users who match this product's delivery conditions.

That is, the marketer creates delivery conditions without knowing how many users they match. For these reasons, the marketer cannot avoid creating engagements that are rarely shown. To solve this problem, this product introduces a screen called live view. Live view aggregates the events that this product recorded and shows the number of users currently using the website, and the counts of the pages those users are viewing and the events they are triggering.

## Approach

This product aggregates the events that it collects itself into the number of users currently using the website and the counts of the pages those users are viewing and the events they are triggering. This product shows these numbers within 10 seconds of each event's occurrence (Figure 1). In the example above, the marketer can check the number of users currently viewing `/cart` and the number of times `add_to_cart` occurred in the last 30 minutes before creating the delivery condition.

![Figure 1 Current state compared with the state after live view is introduced](images/prd-live-view-1.png)

Figure 1: Current state compared with the state after live view is introduced. The top row shows the current state, and the bottom row shows the state after live view is introduced. The numbers in the figure are aggregated from the example in Table 1 shown later.

## New concepts

### Active users

An active user is a user for whom at least one event occurred in the last 30 minutes. 30 minutes is the same length as the session boundary (a session lasts until 30 minutes pass without activity), and an active user is a user whose session has not ended.

### Example

Table 1 shows example events that occurred in the browsers of 4 users during the 40 minutes before 10:30.

| Occurrence time | Visitor ID | Event name | URL |
| --- | --- | --- | --- |
| 09:50 | v-4b10 | page\_view | / |
| 10:02 | v-7f3a | page\_view | /items/123 |
| 10:03 | v-7f3a | add\_to\_cart | /items/123 |
| 10:05 | v-7f3a | page\_view | /cart |
| 10:20 | v-2c9d | page\_view | / |
| 10:21 | v-2c9d | page\_view | /items/456 |
| 10:28 | v-9e11 | page\_view | /items/456 |
| 10:29 | v-9e11 | add\_to\_cart | /items/456 |

This product aggregates these events into the following counts as of 10:30.

- The number of active users is 3. The last event of v-4b10 occurred 40 minutes ago, so this product does not count v-4b10.
- The number of active users per page is 1 for `/cart` and 2 for `/items/456`. Leaving the site does not arrive as an event, so this product counts v-7f3a, which opened `/cart` 25 minutes ago and still has it open, as a user on `/cart`.
- The number of events per event name is 5 for `page_view` and 2 for `add_to_cart`.

## Requirements

### Functional requirements

#### R1 The delivery server shows in live view the number of active users in the last 30 minutes and the per-minute trend of active users.

The per-minute number of active users is the number of users for whom an event occurred during that minute. The number of active users in the last 30 minutes is the upper bound on the number of users who can match a delivery condition. By looking at the per-minute trend, the marketer can tell whether the current number is a temporary increase or a sustained value.

#### R2 The delivery server shows in live view the number of active users per page that each user is currently on.

The number of users per page indicates roughly how many users match a delivery condition that uses a page. The page that a user is currently on is the page of that user's last page view. The delivery server distinguishes pages by the URL path. If the delivery server included query parameters to distinguish pages, it would count the same page as separate pages for each product ID or campaign name, and the numbers of users would be split into small parts.

#### R3 The delivery server shows in live view the number of events in the last 30 minutes per event name.

Custom events represent behaviors used in delivery conditions, such as adding to the cart. By looking at the counts per event name, the marketer can check how often the events that the marketer wants to use in delivery conditions occur.

### Non-functional requirements

#### N1 The delivery server reflects each event in the live view numbers within 10 seconds of the event's occurrence.

If the delivery server reflects events slowly, the marketer reads the state of the site from several minutes ago as its current state. 10 seconds is the sum of up to 5 seconds to record an event after its occurrence and 5 seconds to update the live view numbers.

#### N2 While the marketer has live view open, the delivery server records each event within 5 seconds of its occurrence, including at peak times when 1,000 events arrive per second.

The live view aggregation needs the events of the last 30 minutes. When 1,000 events arrive per second, the events of 30 minutes amount to 1.8 million. If this aggregation delays the recording of events, the display of engagements based on delivery conditions is also delayed.

## Out of scope

- Showing the visitor IDs or events of individual users
- Showing the number of users who match a condition that combines a page and an event name
- Aggregating periods earlier than the last 30 minutes

## References

- Google, "[\[GA4\] Realtime report](https://support.google.com/analytics/answer/9271392?hl=ja)", Analytics Help

# PRD: Cross-session delivery conditions

## Background

A user's consideration does not always end within one session. About 70% of users who add a product to their cart purchase it within 1 hour, and the remaining about 30% take time to consider, such as a day or a week ([TOKYO GATE](https://www.commercepick.com/archives/85642)). Therefore, the marketer wants to find users who are in the middle of considering from their behavior in previous sessions and show them a popup when they visit again. For example, the marketer shows a coupon when a user who added a product to the cart the previous day without purchasing it visits again. However, behavior conditions in this product can currently count only the number of events that occurred in this session, and the marketer cannot specify this condition. To use behavior in previous sessions as a condition in Google Tag Manager (GTM), someone must write JavaScript in a Custom HTML tag that records the behavior and stores it in a cookie ([Portent](https://portent.com/blog/analytics/how-to-implement-cookie-exceptions-and-triggers-in-gtm.htm)). Furthermore, Safari limits the lifetime of cookies set by JavaScript to a maximum of 7 days ([ITmedia Alternative Blog](https://blogs.itmedia.co.jp/agile/2025/06/GTM100DAY_DAY88.html)). Because of this limit, if a Safari user does not visit for 7 days or more, the behavior up to that point disappears from the cookie. That is, each time the marketer targets popups by behavior in previous sessions, an engineer must do work, and even with that work, how long the behavior can be kept depends on the browser. For these reasons, even when the marketer thinks of guidance for users who left in the middle of considering and came back, the marketer cannot try it. To solve this problem, the product lets the marketer choose the past N days, in addition to this session, as the period over which behavior conditions count.

## Approach

The delivery server of this product records each user's events with a visitor ID and retains them without an expiration. The expiration of the visitor ID is extended to about 400 days later each time the user visits in the same browser. Therefore, if the period that behavior conditions count is extended to the past N days, the marketer can set the condition in the example above without writing code (Figure 1).

![Figure 1 Comparison of the current state and the state after the change](images/prd-cross-session-1.png)

Figure 1: Comparison of the current state and the state after the change. The top row shows one user's sessions in time order, and the spacing is not proportional to the actual time. The two bars below are the ranges in which the delivery server counts events for behavior conditions. Currently, the delivery server counts only the events in the current session. After the change, the delivery server counts events from 24 hours before the time of evaluation, so it can also count add\_to\_cart in the previous day's session.

## Requirements

### Functional requirements

#### R1 The delivery server accepts, for each behavior condition, the registration of "this session" or "past N days" as the period over which it counts.

"This session" counts in the same way as the existing behavior conditions. "Past N days" represents the number of events that occurred from N×24 hours before the time of evaluation, and includes the events that occurred in this session. The past N days are delimited by time, not by calendar day. If they were delimited by calendar day, the length of the counted range would vary with the time of evaluation. If the past 1 day counted from 0:00 of the current day, a user who added a product to the cart at 23:00 and revisited at 0:05 the next day would not have that behavior counted.

N is an integer from 1 to 30. The time users take to consider between adding a product to the cart and purchasing it is a day or a week, so 30 days can include users who are in the middle of considering. Behavior earlier than that does not necessarily represent the user's current consideration.

Table 1 shows an example registration of the condition in the example in the background. The table omits the template fields.

| Setting | Value |
| --- | --- |
| Target page | Pages whose path starts with / (prefix match) |
| Delivery period | 2026-12-20 00:00 – 2026-12-31 23:59 |
| Combination | Match all |
| Behavior condition 1 | add\_to\_cart at least 1 time in the past 1 day |
| Behavior condition 2 | purchase fewer than 1 time in the past 1 day |

Table 2 shows an example in which three users open a page at 2026-12-21 10:00 during the delivery period of the popup in Table 1.

| Visitor ID | Earlier events | Popup |
| --- | --- | --- |
| v-7f3a | 12-20 15:00 add\_to\_cart | Shown (in the past 1 day, add\_to\_cart 1 time, purchase 0 times) |
| v-2c9d | 12-20 15:00 add\_to\_cart, 12-20 15:05 purchase | Not shown (in the past 1 day, purchase 1 time) |
| v-91be | 12-19 09:00 add\_to\_cart | Not shown (in the past 1 day, add\_to\_cart 0 times) |

### Non-functional requirements

#### N1 The delivery server records events that arrive from the same browser after 30 days as events of the same user as before.

If the delivery server can no longer identify the user, it cannot count the behavior that the user performed in the past N days. 30 days is the upper limit of N set in R1. However, this requirement excludes users who return after 8 days or more when Safari has limited the retention period of the visitor ID cookie to 7 days (DD: Collecting events). This is because the browser imposes this limit, and the delivery server cannot remove it.

## Out of scope

- Behavior conditions that count behavior performed in other browsers or on other devices together
- Behavior conditions that count over a period specified by dates
- Behavior conditions that use the order of actions (for example, not purchasing after adding a product to the cart)
- Naming behavior conditions and reusing them in multiple popups

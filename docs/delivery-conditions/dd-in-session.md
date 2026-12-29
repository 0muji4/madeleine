# DD: In-session delivery conditions

## Background

PRD: In-session delivery conditions requires the delivery server to accept the registration of behavior conditions as delivery conditions of a popup (R1). A behavior condition is a condition on the number of events that occurred in this session. The marketer registers behavior conditions in the audience of the popup, divided into shared conditions, which are required of every user to whom the popup is shown, and "or" groups, of which a user needs to match only one (R2). The operator pages show the audience as a sentence (R4). The website shows the popup on the displayed page at the moment the user meets the behavior conditions (R3), and shows it within 1 second after the user meets them (N1). A session is a series of actions from when the user starts using the site until 30 minutes pass without any action.

The current architecture cannot meet N1. The SDK batches events for up to 1 second before sending them, and the delivery server returns the popup to show in the response to that request. Therefore, after the event that meets the conditions occurs, the wait for batching alone uses up the whole 1 second, and the round trip to the delivery server takes additional time. In addition, the delivery server does not record session boundaries, so as things stand, the delivery server cannot count the events that occurred in this session.

The question this DD answers is: who must learn that the user met the behavior conditions, at what point, and from which range of events, so that the website can show the popup on that page within 1 second after the user meets the conditions.

## Overview

The SDK and the delivery server show a popup with behavior conditions in the following order (Figure 1).

1. The SDK sends page views and events whose event name is used in behavior conditions immediately, without waiting to batch them (Q2). The SDK batches other events for up to 1 second, as before. The delivery server passes the event names used in behavior conditions to the SDK in the response. The SDK leaves an interval of at least 0.5 seconds between the requests it sends from one tab.
2. After the delivery server records the events in the request, it determines the visitor's current session from the occurrence times of the recorded events (Q3). An event that comes 30 minutes or more after the previous event is the start of the current session.
3. For each page view in the request and each event used in behavior conditions, the delivery server uses that event as the trigger, counts the events that occurred from the start of the current session up to the triggering event, and evaluates the behavior conditions (Q1). For event name conditions, the delivery server reads the matching events from newest to oldest and stops reading when the count reaches the count in the condition. For page view conditions, the delivery server reads up to 10,000 page views from newest to oldest and counts them (Q4). Among the popups whose target page, delivery period, and audience all match and that the visitor has not already been shown, the delivery server selects the one with the most recent registration time. The delivery server attaches the ID of the event that triggered the evaluation to the selected popup and returns it in the response.
4. The SDK shows a popup with behavior conditions as soon as it arrives. If the user has moved from the page where the triggering event occurred to another page, the SDK discards the popup without showing it. The SDK shows a popup without behavior conditions 5 seconds after the page view occurs, as before.

![Figure 1 Architecture for showing popups with behavior conditions](images/dd-in-session-1.svg)

Figure 1: Architecture for showing popups with behavior conditions. The top row shows the processing that the SDK performs in the website page, and the bottom row shows the processing of the delivery server. The colored boxes are the processing that the design questions in this DD decide. The text in parentheses names the design question that decides that processing.

In this architecture, the following four points involve trade-offs between options and require a decision.

- Where to evaluate behavior conditions (Q1, R3, N1): The evaluation lives in one place, the delivery server, and counts events that occurred in other tabs too; in exchange, the display waits for the round trip to the delivery server.
- When to send the events used for evaluation (Q2, N1): The SDK limits the events it sends without batching to those used for evaluation; in exchange, the delivery server passes the event names used in conditions to the SDK. In addition, the SDK keeps the requests from one tab to 120 or fewer per minute; in exchange, it sends condition events that occur in quick succession up to 0.5 seconds late.
- Session boundaries (Q3, R1): The delivery server keeps no new state for sessions; in exchange, at each evaluation it searches the visitor's events backward 30 minutes at a time.
- How to count (Q4, N1): The processing time of an evaluation stays below a fixed limit regardless of the number of events in the session; in exchange, there is one more index, and the time to record events increases slightly.

## Q1 Where to evaluate behavior conditions

R3 requires the website to show the popup at the moment the user meets the behavior conditions, and N1 limits the delay to 1 second. The number of events that occurred in this session determines whether a behavior condition is met. A session is a series of actions per visitor, so events that occurred in other tabs of the same browser also count.

### Chosen design: The delivery server evaluates

The delivery server records the events of all of the visitor's tabs. Therefore, the delivery server can count the events in this session, including events that occurred in other tabs. The delivery server evaluates the behavior conditions in the same processing as the already-shown check. Because the evaluation lives in one place, the delivery server, the SDK for apps can also use the same evaluation.

With this method, the SDK sends the events and waits for the round trip, in which the delivery server evaluates and returns the response, before showing the popup. Because of Q2, events used for evaluation do not wait to be batched, so the round trip and the evaluation can use almost all of the 1 second.

### Rejected alternative: The SDK evaluates

In Firebase In-App Messaging, the SDK built into the app shows a message triggered by an event specified as the trigger ([Firebase](https://firebase.google.com/docs/in-app-messaging/modify-message-behavior)). In this product as well, one possible method is for the delivery server to pass the candidate popups, the behavior conditions, and the number of events in this session to the SDK when a page opens. After that, the SDK counts the events that occur in the page and shows the popup without waiting for communication at the moment the conditions are met. This method does not wait for a round trip, so it meets N1 most reliably.

However, the SDK does not know about events that occurred in other tabs until the next page opens and it receives the counts from the delivery server. For example, suppose a popup shows a coupon to users who meet both "at least 3 page views of pages whose path starts with /items/" and "add\_to\_cart fewer than 1 time". For this popup, consider a user who views product pages 3 times in tab A and then adds a product to the cart in tab B. The SDK in tab A still counts add\_to\_cart as 0, so when the next event occurs in tab A, it treats "add\_to\_cart fewer than 1 time" as met and shows the coupon to a user who has added a product to the cart. This goes against the marketer's intent to show the coupon to users who have not yet added a product to the cart. Furthermore, the evaluation must be implemented separately in the SDKs for the web and for apps and maintained so that they return the same results.

## Q2 When to send the events used for evaluation

Because the delivery server evaluates according to Q1, the event that meets the conditions must reach the delivery server, and the response must return to the SDK, within 1 second after the event occurs (N1). The SDK currently batches events for up to 1 second before sending them. The wait for batching alone uses up the whole 1 second, so the SDK must send the events used for evaluation without waiting to batch them. The events used for evaluation are page views and events whose event name the marketer specified in a behavior condition.

### Chosen design: Send only page views and events used in conditions without batching

The SDK sends page views and events whose event name is used in behavior conditions at the end of the task in which the event occurred. The SDK also puts other events that occurred in the same task into the same request. Therefore, if page\_view and a custom event occur in the same task right after a page opens, the SDK sends them in one request, as before. The SDK batches other events for up to 1 second, as before.

The delivery server includes in the response the event names used in the behavior conditions of popups that are in their delivery period and that the visitor has not already been shown. The delivery server does not show an already-shown popup to the same visitor again, so the SDK does not need to send the events in that popup's conditions without batching. The SDK saves these event names in localStorage and uses them in other tabs of the same browser too. The SDK always sends page views without batching because the SDK of a first-time user has not yet received the event names, and the first page view can meet a condition. For example, the first page view can meet "at least 1 page view of /cart".

The requests that this method adds are at most one each time a page opens, plus one for each event used in conditions. Events not used in conditions are batched as before.

If an event used in conditions occurs frequently, the number of requests sent without batching has no upper limit. For example, if the marketer uses in a condition an event that the website sends on every scroll, one tab can send hundreds of requests per minute. These requests exceed the per-visitor-ID limit set by protecting event intake, and the delivery server rejects them. The SDK resends the events of the rejected requests and the delivery server records them, but the delivery server does not evaluate on that request, so the popup does not appear.

Therefore, the SDK leaves an interval of at least 0.5 seconds between the requests it sends from one tab. When a condition event occurs within 0.5 seconds after the previous send, the SDK sends it when 0.5 seconds have passed since the previous send, and also puts the events that occurred in the meantime into the same request. Therefore, the requests sent with this interval stay at 120 or fewer per minute for one tab. Because of this interval, the sending of condition events that occur in quick succession is delayed by up to 0.5 seconds. However, when the tab becomes hidden, the SDK sends without waiting for this interval. This is because, if the user closes the tab, the SDK can no longer send the events that are waiting.

### Rejected alternative: Send all events without batching

Another possible method is for the SDK to send all events at the end of the task in which they occurred. With this method, the SDK does not need to know which events are used in conditions, and the delivery server does not need to pass event names.

However, even on websites that do not use behavior conditions, the number of requests increases by the number of events that were previously batched within 1 second. For example, if 5 events occur in separate tasks within 1 second, the requests increase from 1 to 5. Both methods meet N1, so this DD adopts the chosen design, which does not increase the frequent sending.

## Q3 Session boundaries

The behavior conditions in R1 are the number of events that occurred in this session. A session is a series of actions from when the user starts using the site until 30 minutes pass without any action. In this DD, an action is an event recorded on the delivery server, and sessions are split per visitor ID. The delivery server does not record session boundaries on events, so to count, the delivery server must determine which event the current session started from.

### Chosen design: Determine it from the occurrence times of recorded events

At each evaluation, the delivery server determines the start of the current session by searching the visitor's events backward 30 minutes at a time from the occurrence time of the triggering event. Specifically, the delivery server repeats the following search.

1. Set the reference time to the occurrence time of the triggering event.
2. Search for the oldest event that occurred within the 30 minutes before the reference time.
3. If an event is found, set its occurrence time as the new reference time and return to step 2. If none is found, the reference time at that point is the start of the current session.

Between the event found in step 2 and the reference time, every interval between events is less than 30 minutes, so the delivery server does not need to check them one by one. The delivery server can perform the search in step 2 with the existing index (visitor\_id, occurred\_at, received\_at).

With this method, the length of the session, not the number of events in it, determines how many times the search repeats. For example, if a faulty page keeps reloading every 0.5 seconds for a day, the visitor's session consists of 172,800 events. On a delivery server that has recorded 1.5 million events, the delivery server can determine the start of this session in 50 searches, which take 0.6 ms at the median.

With this method, neither the SDK nor the delivery server keeps any new state for sessions. The table that records events also gets no new column. The delivery server runs the evaluation query only when the candidates include a popup with behavior conditions.

### Rejected alternative: Issue a session ID and attach it to events

GA4 issues a session ID (ga\_session\_id) when a session starts and attaches it to each event in that session ([Google](https://support.google.com/analytics/answer/9191807)). In this product as well, one possible method is for the delivery server to issue a session ID in a cookie with a 30-minute expiration and to record it attached to events. With this method, the counting query only needs to match the session ID.

However, the delivery server extends the cookie's expiration each time it accepts events and writes the session ID to every event. This cost applies to every request, even on websites that do not use behavior conditions. The chosen design determines session boundaries with the existing index, so the cost applies only to the evaluation of behavior conditions. Both methods meet R1, so this DD adopts the chosen design, which keeps the load of the frequent event intake small.

## Q4 How to count

N1 requires the website to show the popup within 1 second after the user meets the behavior conditions. This requirement also applies to visitors with many events. The number of events in one session has no upper limit. For example, if a faulty page keeps reloading every 0.5 seconds, the session never breaks and consists of 172,800 events in a day. The frequency of these requests does not exceed the per-visitor-ID limit set by protecting event intake, so the delivery server accepts all of them. Therefore, the delivery server must finish the evaluation within a fixed time, however many events the session has.

### Chosen design: Set an upper limit on the number of events read

The delivery server sets an upper limit, independent of the number of events in the session, on the number of events it reads in one evaluation. The way to set the limit differs between event name conditions and page view conditions.

To evaluate an event name condition, the delivery server needs to know not the exact count but whether the count reaches the count in the condition. For example, "add\_to\_cart at least 1 time" is decided as met as soon as one matching event is found, and "add\_to\_cart fewer than 1 time" is decided as not met as soon as one is found. Therefore, the delivery server creates a new index that includes the event name (visitor\_id, name, occurred\_at). Using this index, the delivery server reads the events with the event name in the condition, from newest to oldest, within the range from the start of the session to the triggering event, and stops reading when the count reaches the count in the condition. Therefore, the number of events read stays at or below the count in the condition and does not grow however many events with other event names exist. Even for the visitor above whose reloads continued for a day, the evaluation of "add\_to\_cart at least 1 time" finishes in 0.06 ms at the median.

The delivery server evaluates page view conditions by URL path. As with the target page check, the delivery server evaluates using the path with percent-encoding decoded. PostgreSQL has no function that decodes percent-encoding. Therefore, the delivery server reads page views from newest to oldest and then counts those that match the path in the condition. With this method, whether reloads continue on the path in the condition or on a path that does not match the condition, the number of page views read grows with the number of page views in the session. Therefore, the delivery server reads at most 10,000 page views in one evaluation. The index above also includes the URL, so the delivery server can read the URLs of page views without reading the table. Even for the visitor above whose reloads continued for a day, reading and evaluating 10,000 page views finishes in 5 ms at the median and 12 ms at the maximum. A person is unlikely to continue 10,000 page views without a break at intervals of less than 30 minutes. Therefore, the visitors for which this limit cuts off the reading are almost entirely limited to visitors such as pages that keep reloading.

With this method, there is one more index, so the delivery server also updates this index each time it records an event. When 100,000 events are recorded at once and measured, the index update increases the recording time by about 5.5 µs per event. Recording at peak is about 1,000 events per second (PRD: Recording events), so the added processing is equivalent to about 0.5% of one CPU core.

### Rejected alternative: Read all events in the session and count them

Another possible method is for the delivery server to read all events in the session and count them for each condition. With this method, no additional index is needed, and the time to record events does not change.

However, the processing time of the evaluation is proportional to the number of events in the session. For the visitor above whose reloads continued for a day, just reading the events in the session takes about 130 ms, and this evaluation repeats on every reload. This processing time has no upper limit, so the longer the reloads continue, the closer the time until the popup appears for that visitor gets to the 1 second of N1, and much of PostgreSQL's processing capacity goes to that visitor's evaluations. Therefore, this DD adopts the chosen design, which can set an upper limit on the processing time of the evaluation.

## Detailed design

### Storing behavior conditions

The delivery server stores behavior conditions in a new table, as rows for each popup. A row consists of the event name, the URL path and match type for page views, the count, "at least" or "fewer than", and the place of the row. The place is either the shared conditions or the number of an "or" group. A popup without behavior conditions has no rows in this table, and the delivery server evaluates it only by the target page and the delivery period.

The count is 1 or more. "At least 0 times" is always met and "fewer than 0 times" is never met, so neither can express the marketer's intent.

### Evaluation

After the delivery server records the events in the request, it uses each page view and each event whose event name is used in behavior conditions as a trigger, and decides the popup to show in the following order.

1. Using the URL path of the triggering event and the time the request was accepted, the delivery server takes as candidates the popups that match the target page and the delivery period and that the visitor has not already been shown. When a page view is the trigger, popups without behavior conditions are also candidates. When a custom event is the trigger, only popups with behavior conditions are candidates. This is because the delivery server has already evaluated popups without behavior conditions on the page view of that page.
2. If the candidates include a popup with behavior conditions, the delivery server determines the start of the current session (Q3) and, for each event name and path used in the candidates' conditions, counts the events from the start of the session up to the triggering event (Q4). The delivery server does not count events in the same request that occurred after the trigger. This is because R3 requires the popup to appear at the moment the user meets the conditions, so events after that moment must not change the evaluation.
3. The delivery server evaluates the audience of each candidate with the counts. A candidate matches when all rows of the shared conditions are met and there is at least one group whose rows are all met. A candidate without groups is evaluated only by the shared conditions. Among the candidates that match, the delivery server selects the one with the most recent registration time.

In this evaluation, a condition made only of "fewer than" is met on the first page view of the session. The SDK shows that popup without waiting after that page view.

### Response

The delivery server adds the event names used in behavior conditions to CollectResponse. Because custom events, not only page views, can now be triggers, PopupDecision holds the ID of the triggering event and the wait time until display. The field numbers do not change, so renaming fields does not change the serialized binary.

```proto
message CollectResponse {
  // One entry for each event that triggers showing a popup.
  repeated PopupDecision decisions = 1;
  // Event names used in the behavior conditions of popups that are in their delivery period and not yet shown to the visitor.
  repeated string condition_event_names = 2;
}

message PopupDecision {
  // ID of the event that triggered the popup decision.
  string event_id = 1;
  Popup popup = 2;
  // Wait time (milliseconds) from the occurrence of the triggering event to display. 0 for popups with behavior conditions.
  uint32 delay_ms = 3;
}
```

The SDK shows the popup when delay\_ms has elapsed since the triggering event occurred. If the popup arrives after that point, the SDK shows it as soon as it arrives. If the user has moved from the page of the triggering event to another page, the SDK discards the popup without showing it.

### At most one per page

On a page where the SDK has shown a popup, the SDK discards popups that arrive later. If a popup with behavior conditions arrives while the SDK is waiting to show a popup 5 seconds after a page view, the SDK shows the latter immediately and cancels the display after 5 seconds. This is to show the guidance first to a user who is hesitating.

### Display within 1 second

The time from the occurrence of the event that meets the conditions to the display consists of the wait until the end of the task, the wait to leave an interval between sends, the round trip to the delivery server, and the time of the recording and evaluation queries. The wait to leave an interval between sends applies only to condition events that occur within 0.5 seconds after the previous send, and is at most 0.5 seconds. Of these, the time of the recording and evaluation queries can grow as the number of recorded events grows.

On a delivery server that has recorded 1.5 million events sent by 100,000 visitors over two and a half months, processing a request from a visitor with 20 page views in the last 20 minutes takes 2.5 ms at p95 and 4.8 ms at the maximum. Even for a visitor whose reloads every 0.5 seconds continued for a day, as described in Q3 and Q4, the delivery server determines the start of the session in 0.6 ms at the median. The evaluation of an event name condition finishes in 0.06 ms, and the evaluation of a page view condition finishes in 5 ms.

When the browser, the delivery server, and PostgreSQL run on the same machine and the time from a button click to the display of the popup is measured in Chrome, the median is 21 ms and the maximum is 53 ms. This time does not include the network round-trip time between the browser and the delivery server. Therefore, if the round trip is less than about 900 ms, the display stays within 1 second. Even for a condition event that waited 0.5 seconds to leave an interval between sends, if the round trip is less than about 450 ms, the display stays within 1 second.

### Operator pages

The pages for registering and changing popups get input fields for the audience. The fields are divided into the shared conditions and the "or" groups, and the marketer lists rows of behavior conditions in both. These pages are HTML forms that the delivery server generates without JavaScript, so the marketer adds rows and groups with the buttons "Add a condition" and "Add a group", and removes a row with the button "Remove" next to it. When the marketer presses a button, the browser sends the values entered so far to the delivery server, and the delivery server returns a page that keeps those values and in which the row or the group is added or removed. Browsers do not carry a chosen image file over to the next page. Therefore, the delivery server stores the image that was sent and returns the page with that image already specified. The delivery server does not register empty rows and empty groups.

Each time the delivery server returns this page, it shows the entered audience as a sentence (R4). When the marketer presses the button "Update the description", the marketer can check, before registering, a sentence that reflects the last values entered. The list page shows the audience as the same sentence.

## References

- Firebase, "[Modify behavior of Firebase In-App Messaging messages](https://firebase.google.com/docs/in-app-messaging/modify-message-behavior)", Firebase Documentation
- Google, "[Dimensions and metrics](https://support.google.com/analytics/answer/9191807)", Analytics Help

# PRD: Retaining and viewing events

## Background

To design engagements that match user behavior, the marketer checks which pages real users viewed, in what order, and what they did.

For that, the marketer needs to select the user to view from a list of the events recorded on the delivery server, and needs that user's events to appear from the newest.

However, the marketer has no way yet to view the events recorded on the delivery server. Therefore, the marketer designs engagements without checking the behavior of real users. To solve this problem, the delivery server retains the events it records and shows the events of a specified user from the newest.

## Requirements

### Functional requirements

#### R1 The delivery server shows a list of the visitor IDs of the users who generated events in a specified period.

To show the events of one user in R2, the delivery server needs that user's visitor ID to be specified. This list provides the candidates from which the marketer chooses the visitor ID to specify. To help the marketer choose one of them, the delivery server shows, for each visitor ID, the number of events in the period and the occurrence time of the last one.

If no period is specified, the delivery server shows the list for the 7 days up to today, because we expect the period specified when choosing a user to be about one week (N3).

#### R2 The delivery server shows the events of the user with a specified visitor ID from the newest.

Each event shown includes the occurrence time, the event name, the event parameters, and the URL of the page where the event occurred. The occurrence times show the intervals between actions. For example, they show that the user opened the cart page about two and a half minutes after adding an item to the cart. The URL shows the page where a custom event occurred. Note that the website resends events that occurred while the delivery server was stopped after the delivery server restarts, so the order in which events are recorded can differ from the order in which they occurred. The delivery server orders events by when they occurred, not by when they were recorded. It shows the newest first, so that the marketer sees the latest behavior of the user on opening the page and goes back from there.

### Non-functional requirements

#### N1 The delivery server retains recorded events with no time limit.

An organization sometimes needs past events to investigate abuse, to find the causes of system failures, and to keep the records that laws or internal rules require. With the events, the organization can trace afterwards what happened to which user, when, and on which page. However, no one knows in advance when abuse or a failure will be found, and how long records must be kept differs by the laws and rules that the organization follows. Therefore, the delivery server sets no limit on retention, and the organization decides when to delete events.

Assume 1 million users a day across the website and the app, each generating 30 events a day. Then the delivery server records 30 million events a day. One record takes about 355 bytes including indexes, so the recorded events amount to about 10.7 GB a day (30 million events × 355 bytes) and about 3.9 TB a year (10.7 GB × 365 days).

#### N2 In R1 and R2, the delivery server shows events within 2 months of their occurrence.

What the marketer checks in R2 is the user's behavior from the start of their consideration to their decision. The time between adding an item to the cart and buying it is a day or a week ([TOKYO GATE](https://www.commercepick.com/archives/85642)), so 2 months are enough to follow the course of a consideration. Google Analytics 4 also lets a property choose 2 months or 14 months as the retention period of the event-level data used in explorations, the reports that show events per user ([Google Analytics Help](https://support.google.com/analytics/answer/7667196)). Without a limit on the range shown, the delivery server would have to keep all events, which grow by about 3.9 TB a year under N1, in a state where it can show them quickly.

#### N3 The delivery server shows the list of visitor IDs for a one-week period within 10 seconds.

The list in R1 provides the candidates for choosing the user to view in R2. We expect the period specified when choosing a user to be about one week. 10 seconds is a guideline for the upper limit of how long a person waiting for a screen to respond can keep their attention on that screen ([Nielsen Norman Group](https://www.nngroup.com/articles/response-times-3-important-limits/)).

## Out of scope

- Checking in real time the events of users who are using the website right now
- Viewing events older than 2 months on the delivery server
- Letting engineers change the period shown in R1 and R2
- Letting marketers use R1 and R2 from their own devices

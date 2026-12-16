# PRD: Retaining and viewing events

## Background

To design engagements that match user behavior, the marketer checks which pages real users viewed, in what order, and what they did.

For that, the marketer needs to select the user to view from a list of the events recorded on the delivery server, and needs that user's events to appear in order of occurrence.

However, the marketer has no way yet to view the events recorded on the delivery server. Therefore, the marketer designs engagements without checking the behavior of real users. To solve this problem, the delivery server retains the events it records and shows the events of a specified user in order of occurrence.

## Requirements

### Functional requirements

#### R1 The delivery server shows a list of the visitor IDs of the users who generated events in a specified period.

To show the events of one user in R2, the delivery server needs that user's visitor ID to be specified. This list provides the candidates from which the marketer chooses the visitor ID to specify.

#### R2 The delivery server shows the events of the user with a specified visitor ID in order of occurrence.

Each event shown includes the occurrence time, the event name, the event parameters, and the URL of the page where the event occurred. The occurrence times show the intervals between actions. For example, they show that the user opened the cart page about two and a half minutes after adding an item to the cart. The URL shows the page where a custom event occurred. Note that the website resends events that occurred while the delivery server was stopped after the delivery server restarts, so the order in which events are recorded can differ from the order in which they occurred. The delivery server shows events in the order in which they occurred, not the order in which they were recorded.

### Non-functional requirements

#### N1 The delivery server retains recorded events with no time limit.

Assume 1 million users a day across the website and the app, each generating 30 events a day. Then the delivery server records 30 million events a day. Assuming 300 bytes per event, the recorded events amount to about 9 GB a day (30 million events × 300 bytes) and about 3.3 TB a year (9 GB × 365 days).

#### N2 The delivery server shows the list of visitor IDs for a one-week period within 10 seconds.

The list in R1 provides the candidates for choosing the user to view in R2. We expect the period specified when choosing a user to be about one week. 10 seconds is a guideline for the upper limit of how long a person waiting for a screen to respond can keep their attention on that screen ([Nielsen Norman Group](https://www.nngroup.com/articles/response-times-3-important-limits/)).

## Out of scope

- Checking in real time the events of users who are using the website right now

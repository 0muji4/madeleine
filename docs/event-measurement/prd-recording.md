# PRD: Recording events

## Background

The product shows engagements that match user behavior based on the events recorded in the delivery server. Therefore, the recorded events need to match the actions that users actually took.

At peak, about 1,000 events per second reach the delivery server. If the delivery server cannot accept this volume, some of the events that arrive are lost without being recorded.

In addition, the website resends events that occurred while the delivery server was down after the server resumes, so the same event can arrive twice. If the delivery server goes down right after the browser sends an event, the browser cannot tell whether the event was recorded. In this case, the website resends that event as well.

Furthermore, if recording is delayed, the user's behavior may not be recorded before the user leaves the site.

That is, if the delivery server simply writes the events as they arrive, the recorded events diverge from actual behavior. As a result, the product shows engagements to users who do not match the delivery conditions, or does not show them to users who do. To solve this problem, the delivery server records the events that arrive without loss, without duplicates, and within 5 seconds of occurrence.

## New concepts

### Same event

The same event refers to one event that occurred from one action of a user. An event that arrives twice because of resending is the same event. In contrast, when a user adds the same product to the cart twice, the two events are two different events even if their event names and event parameters are identical.

## Requirements

### Functional requirements

#### R1 The delivery server records the events that arrive without loss.

If an event is missing, the record shows an action that the user took as an action the user did not take. For example, if the event of adding a product to the cart is missing, the user is recorded as a user who only viewed the product page.

#### R2 The delivery server records the same event as one event even if it arrives two or more times.

If the delivery server records the same event twice, the user is recorded as having added the product to the cart twice. However, when the user actually adds the same product to the cart twice, the delivery server needs to record those two events as two events.

### Non-functional requirements

#### N1 The delivery server records events while meeting R1 and R2 even when about 1,000 events per second arrive at peak.

This volume is estimated from the following assumptions. Events from apps also reach the delivery server, so the combined website and app users are assumed to be 1 million per day. If one user generates 30 events per day, there are 30 million events per day. This is about 347 events per second on average (30 million ÷ 86,400 seconds). Assuming that three times the average arrives at peak, the peak is about 1,000 events per second.

#### N2 The delivery server records events within 5 seconds of occurrence.

The faster the delivery server records events, the sooner the product can use a user's behavior in delivery conditions while the user is on the site. The value of 5 seconds is an upper limit set as a target for that speed.

## Out of scope

- Showing events that arrived out of order because of resending in the order they occurred

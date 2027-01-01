# PRD: Comparing effectiveness

## Background

With a control group, the effect of a popup can be measured as the difference in behavior between the treatment group and the control group. Therefore, the marketer wants to compare, between the two groups, the ratio of users who took the action that the popup encourages, such as a purchase. For example, if the purchase rate of the group shown a coupon is 12% and that of the control group is 10%, the coupon can be considered to have raised the purchase rate by 2 points. However, this product currently does not aggregate and show the behavior of the two groups. The live view shows the recent numbers of active users and events, not ratios per group. To compare them in GA4, the website and the app need to send each user's group to GA4 too and build the aggregation. That is, even with a control group, the marketer needs an engineer's work to obtain the difference. To solve this problem, the delivery server shows, for the two groups, the ratio of users who took the action the popup encourages.

## Approach

The marketer registers the event of the action that the popup encourages as a conversion event. The delivery server counts, per group, the users who matched the delivery conditions, and shows the ratio of those who converted as the conversion rate. This lets the marketer check the difference in the example above without an engineer's work (Table 1).

## New concepts

### Conversion

A conversion is a user taking the action that a popup encourages. The marketer registers the event that represents that action as the conversion event. For a coupon popup, purchase is the conversion event. The conversion rate is the ratio of users who converted within the conversion window after matching the delivery conditions, among the users who matched them. Braze also counts, as conversion events, the actions that users take within a set time after receiving a message or being assigned to the control group ([Braze](https://www.braze.com/docs/user_guide/engagement_tools/campaigns/testing_and_more/conversion_events/)).

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration of the conversion event and the conversion window, for each popup.

The conversion window is the number of days after matching the delivery conditions within which a conversion is counted, and is an integer from 1 to 30. Without a conversion window, a purchase months after matching the delivery conditions would also count as an effect of the popup. The time a user spends considering a purchase after adding a product to the cart is one day or one week ([TOKYO GATE](https://www.commercepick.com/archives/85642)). Therefore, 30 days covers users who considered a purchase after seeing the popup and then purchased.

#### R2 The website and the app send, as an event that identifies the popup, the fact that a user in the control group matched the delivery conditions.

For a user in the treatment group, the impression event of the popup tells when the user matched the delivery conditions. Users in the control group are not shown the popup, so without this event, neither the time to start counting conversions nor the number of users in the control group is known.

#### R3 The delivery server shows the conversion rates of the treatment group and the control group.

The conversion rate of the treatment group also includes conversions that would have occurred without the popup. When the delivery server shows the conversion rate of the control group next to it, the marketer can check the difference between the two as the effect of the popup. Table 1 shows an example of the values that the delivery server shows for a popup whose treatment group is 10%.

| Group | Users who matched the delivery conditions | Users who converted | Conversion rate |
| --- | --- | --- | --- |
| Treatment group | 4,000 | 480 | 12.0% |
| Control group | 4,000 | 400 | 10.0% |

In this example, the delivery server shows the two conversion rates and their difference (2.0 points).

The delivery server computes the two conversion rates from all events since the start of the delivery period, because the marketer wants to know the effect of the popup over the whole delivery period. However many months pass after the delivery ends, the delivery server shows the same results, because the marketer looks back at the effects of past popups when deciding the content of a new one.

### Non-functional requirements

#### N1 The delivery server shows the results of a popup whose delivery period and conversion window add up to 90 days in about 10 seconds, and within 1 minute at most.

The people who look at the results are the marketers of the organization, so the results need not appear as fast as a popup shown to a user. 10 seconds is a guideline for how long a person who waits for a screen can keep their attention on it ([Nielsen Norman Group](https://www.nngroup.com/articles/response-times-3-important-limits/)). Beyond 1 minute, the marketer moves on to other work while waiting for the results. 90 days assumes a popup that is delivered throughout one season.

#### N2 The delivery server needs no new server or paid service to compute the results.

The marketer opens the results page only to decide whether to continue or stop a popup, or to look back at past results. An aggregation that runs only occasionally should not raise the cost that the organization bears.

## Out of scope

- Conversions measured by amount rather than by number of users, such as revenue
- Registering several conversion events for one popup
- Conversion rates computed only from the users who clicked the popup
- Judging whether the difference in conversion rates arose from random variation

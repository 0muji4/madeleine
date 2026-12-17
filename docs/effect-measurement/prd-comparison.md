# PRD: Comparing effectiveness

## Background

With a control group, the effect of a popup can be measured as the difference in behavior between the shown group and the control group. Therefore, the marketer wants to compare, between the two groups, the ratio of users who took the action that the popup encourages, such as a purchase. For example, if the purchase rate of the group shown a coupon is 12% and that of the control group is 10%, the coupon can be considered to have raised the purchase rate by 2 points. However, when there are few users, a difference of this size can also arise from random variation. This product currently does not aggregate and show the behavior of the two groups. The live view shows the recent numbers of active users and events, not ratios per group. To compare them in GA4, the website and the app need to send each user's group to GA4 too and build the aggregation. That is, even with a control group, the marketer needs an engineer's work to obtain the difference and cannot tell whether the difference is due to chance. For these reasons, the marketer cannot decide on evidence whether to continue or stop a popup. To solve this problem, the delivery server shows, for the two groups, the ratio of users who took the action the popup encourages and how reliable the difference is.

## Approach

The marketer registers the action that the popup encourages as a goal. The delivery server counts, per group, the users who matched the delivery conditions, and shows the ratio of those who achieved the goal as the goal rate. This lets the marketer check the difference in the example above and its confidence without an engineer's work (Table 1).

## New concepts

### Goal

A goal is the event that represents the action a popup encourages. For a coupon popup, purchase is the goal. The goal rate is the ratio of users who achieved the goal after matching the delivery conditions, among the users who matched them. Goal, goal rate and confidence, described later, are terms used in KARTE ([KARTE](https://support.karte.io/post/4BnXV8jneRrngE8lhWpbAW)).

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration of the goal event and the period in which goals are counted, for each popup.

The period is the number of days after matching the delivery conditions within which a goal is counted, and is an integer from 1 to 30. Without a period, a purchase months after matching the delivery conditions would also count as an effect of the popup. The time a user spends considering a purchase after adding a product to the cart is one day or one week ([TOKYO GATE](https://www.commercepick.com/archives/85642)). Therefore, 30 days covers users who considered a purchase after seeing the popup and then purchased.

#### R2 The website and the app send, as an event that identifies the popup, the fact that a user in the control group matched the delivery conditions.

For a user in the shown group, the impression event of the popup tells when the user matched the delivery conditions. Users in the control group are not shown the popup, so without this event, neither the time to start counting goals nor the number of users in the control group is known.

#### R3 The delivery server shows the goal rates of the shown group and the control group, and the confidence of their difference.

Confidence is a value that represents how unlikely it is that the difference between the two goal rates arose from random variation. If only the difference is shown, the marketer mistakes a difference that arose by chance among few users for an effect. Table 1 shows an example of the values that the delivery server shows for a popup whose control group ratio is 20%.

| Group | Users who matched the delivery conditions | Users who achieved the goal | Goal rate |
| --- | --- | --- | --- |
| Shown group | 4,000 | 480 | 12.0% |
| Control group | 1,000 | 100 | 10.0% |

In this example, the delivery server shows the difference in goal rates (2.0 points) together with the confidence of that difference.

## Out of scope

- Goals measured by amount rather than by number of users, such as revenue
- Registering several goals for one popup
- Goal rates computed only from the users who clicked the popup

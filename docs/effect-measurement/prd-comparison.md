# PRD: Comparing effectiveness

## Background

With a control group, the effect of a popup can be measured as the difference in behavior between the shown group and the control group. Therefore, the marketer wants to compare, between the two groups, the ratio of users who took the action that the popup encourages, such as a purchase. For example, if the purchase rate of the group shown a coupon is 12% and that of the control group is 10%, the coupon can be considered to have raised the purchase rate by 2 points. However, when there are few users, a difference of this size can also arise from random variation. This product currently does not aggregate and show the behavior of the two groups. The live view shows the recent numbers of active users and events, not ratios per group. To compare them in GA4, the website and the app need to send each user's group to GA4 too and build the aggregation. That is, even with a control group, the marketer needs an engineer's work to obtain the difference and cannot tell whether the difference is due to chance. For these reasons, the marketer cannot decide on evidence whether to continue or stop a popup. To solve this problem, the delivery server shows, for the two groups, the ratio of users who took the action the popup encourages and how reliable the difference is.

## Approach

The marketer registers the event of the action that the popup encourages as a conversion event. The delivery server counts, per group, the users who matched the delivery conditions, and shows the ratio of those who converted as the conversion rate. This lets the marketer check the difference in the example above and its confidence without an engineer's work (Table 1).

## New concepts

### Conversion

A conversion is a user taking the action that a popup encourages. The marketer registers the event that represents that action as the conversion event. For a coupon popup, purchase is the conversion event. The conversion rate is the ratio of users who converted within the conversion window after matching the delivery conditions, among the users who matched them. Braze also counts, as conversion events, the actions that users take within a set time after receiving a message or being assigned to the control group ([Braze](https://www.braze.com/docs/user_guide/engagement_tools/campaigns/testing_and_more/conversion_events/)). Confidence, described later, is a term used in KARTE ([KARTE](https://support.karte.io/post/4BnXV8jneRrngE8lhWpbAW)).

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration of the conversion event and the conversion window, for each popup.

The conversion window is the number of days after matching the delivery conditions within which a conversion is counted, and is an integer from 1 to 30. Without a conversion window, a purchase months after matching the delivery conditions would also count as an effect of the popup. The time a user spends considering a purchase after adding a product to the cart is one day or one week ([TOKYO GATE](https://www.commercepick.com/archives/85642)). Therefore, 30 days covers users who considered a purchase after seeing the popup and then purchased.

#### R2 The website and the app send, as an event that identifies the popup, the fact that a user in the control group matched the delivery conditions.

For a user in the shown group, the impression event of the popup tells when the user matched the delivery conditions. Users in the control group are not shown the popup, so without this event, neither the time to start counting conversions nor the number of users in the control group is known.

#### R3 The delivery server shows the conversion rates of the shown group and the control group, and the confidence of their difference.

Confidence is a value that represents how unlikely it is that the difference between the two conversion rates arose from random variation. If only the difference is shown, the marketer mistakes a difference that arose by chance among few users for an effect. Table 1 shows an example of the values that the delivery server shows for a popup whose control group ratio is 20%.

| Group | Users who matched the delivery conditions | Users who converted | Conversion rate |
| --- | --- | --- | --- |
| Shown group | 4,000 | 480 | 12.0% |
| Control group | 1,000 | 100 | 10.0% |

In this example, the delivery server shows the difference in conversion rates (2.0 points) together with the confidence of that difference.

## Out of scope

- Conversions measured by amount rather than by number of users, such as revenue
- Registering several conversion events for one popup
- Conversion rates computed only from the users who clicked the popup

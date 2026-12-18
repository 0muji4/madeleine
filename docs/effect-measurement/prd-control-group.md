# PRD: Control groups

## Background

The effect of a popup is the difference in behavior between the users who saw it and the users who did not. Looking only at the purchase rate of the users who saw a popup does not tell whether their purchases came from the popup. Therefore, the marketer wants to compare, among the users who matched the same delivery conditions, the users who saw the popup with the users who did not. For example, when the marketer shows a coupon to users who added a product to the cart on the previous day without purchasing it, the marketer checks whether the coupon increased purchases. However, this product currently shows the popup to every user who matches the delivery conditions, so there are no users to compare with. A comparison with the period before the popup started does not let the marketer separate the effect of the campaign from changes caused by background factors such as the season ([BrainPad, 2025](https://speakerdeck.com/brainpadpr/effect-verification-causal-inference)). On websites, Google no longer offers a free A/B testing tool since Google Optimize ended ([Google](https://support.google.com/analytics/answer/12979939)). Therefore, to have users who are not shown a popup, an organization needs to adopt another company's tool or write the code that randomly assigns users. That is, measuring the effect requires users who matched the same delivery conditions but were not shown the popup, and creating them takes an engineer's work each time. For these reasons, the marketer cannot check whether a popup increased purchases. To solve this problem, this product introduces control groups, in which a part of the users who match the delivery conditions are not shown the popup.

## Approach

The delivery server randomly splits the users who match the delivery conditions into two groups and shows the popup to only one of them (Figure 1). Because the split is random, the only difference between the two groups is whether they saw the popup. Therefore, the difference in purchase rates between the two groups is the effect of the popup.

![Figure 1 The role of the control group](images/prd-control-group-1.svg)

Figure 1: The role of the control group. The delivery server randomly assigns the users who match the delivery conditions to the control group at the registered ratio (20% here). The control group is not shown the popup. The marketer compares the purchase rates of the shown group and the control group to check the effect of the popup.

## New concepts

### Control group

A control group is the set of users who match the delivery conditions of a popup but are not shown that popup. The behavior of the control group represents how users behave when they are not shown the popup. Therefore, the control group is the baseline for comparison with the behavior of the users who saw the popup. Each popup has its own control group.

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration of the ratio of users assigned to the control group for each popup.

The ratio is an integer from 0% to 50%. 0% means that the popup has no control group, and the popup is shown to every user who matches the delivery conditions, as before. The upper limit is 50% because, above it, more users would not see the popup than would see it, only to check its effect.

#### R2 The delivery server randomly assigns the users who match the delivery conditions to the control group at the registered ratio.

If the marketer chose which users to put in which group, the two groups would differ in more than the popup. For example, if users who are likely to purchase gather in one group, the difference in purchase rates does not represent the effect of the popup. A user once assigned stays in the same group for that popup. If the assignment changed, users who were in the control group would later be shown the popup, and the baseline would break. Logged-in users are assigned per user ID, so they are in the same group on the website and in the app.

#### R3 The website and the app do not show the popup to users in the control group, even when they match the delivery conditions.

Table 1 shows an example of four users who matched the delivery conditions of a popup whose control group ratio is 20%.

| User | Group | Popup |
| --- | --- | --- |
| u-1001 | Shown group | Shown |
| v-7f3a | Shown group | Shown |
| v-2c9d | Control group | Not shown |
| u-2002 | Shown group | Shown |

Even if v-2c9d matches the delivery conditions again the next day, v-2c9d stays in the control group, so the popup is not shown.

#### R4 The delivery server does not accept changes to the control group ratio after the delivery starts.

If the ratio changed during delivery, the probability that a user who matches the delivery conditions enters the control group would differ before and after the change. For example, with 10% in the first half and 40% in the second half, the control group would contain more users from the second half. When user behavior changes with the time of year, as at the end of the year, the difference between the two groups would then include the difference in timing and would no longer represent the effect of the popup. Lowering the ratio after the delivery period ends and extending the period causes the same problem, because the users of the extended period join only the shown group. Optimizely also recommends duplicating the experiment instead of changing the traffic allocation of a running experiment ([Optimizely](https://support.optimizely.com/hc/en-us/articles/4410283964301)). A marketer who wants to show the popup to every user registers a new popup whose control group ratio is 0%.

## Out of scope

- Comparing several popups with different content
- A control group shared by several popups

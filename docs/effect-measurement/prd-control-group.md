# PRD: Control groups

## Background

The effect of a popup is the difference in behavior between the users who saw it and the users who did not. Looking only at the purchase rate of the users who saw a popup does not tell whether their purchases came from the popup. Therefore, the marketer wants to compare, among the users who matched the same delivery conditions, the users who saw the popup with the users who did not. For example, when the marketer shows a coupon to users who added a product to the cart on the previous day without purchasing it, the marketer checks whether the coupon increased purchases. However, this product currently shows the popup to every user who matches the delivery conditions, so there are no users to compare with. A comparison with the period before the popup started does not let the marketer separate the effect of the campaign from changes caused by background factors such as the season ([BrainPad, 2025](https://speakerdeck.com/brainpadpr/effect-verification-causal-inference)). On websites, Google no longer offers a free A/B testing tool since Google Optimize ended ([Google](https://support.google.com/analytics/answer/12979939)). Therefore, to have users who are not shown a popup, an organization needs to adopt another company's tool or write the code that randomly assigns users. That is, measuring the effect requires users who matched the same delivery conditions but were not shown the popup, and creating them takes an engineer's work each time. Furthermore, when a popup reduces purchases, it affects every user who matches the delivery conditions. For these reasons, the marketer shows a popup to every user without being able to check whether it increases or reduces purchases. To solve this problem, this product lets the marketer compare the effect on a part of the users before delivering the popup to every user, and introduces control groups as the baseline of the comparison.

## Approach

For each popup, the marketer chooses whether to compare its effect or to deliver it to every user. To compare the effect, the delivery server randomly chooses two groups of the same percentage from the users who match the delivery conditions, and shows the popup to only one of them (Figure 1). Because the choice is random, the only difference between the two groups is whether they saw the popup. Therefore, the difference in purchase rates between the two groups is the effect of the popup. Users who are in neither group do not take part in the comparison. When the marketer compares the effects of several popups at the same time, the delivery server lets each user take part in only one of the comparisons. After checking the effect, the marketer delivers a popup with the same content to every user.

![Figure 1 The role of the control group](images/prd-control-group-1.svg)

Figure 1: The role of the control group. From the users who match the delivery conditions, the delivery server randomly chooses the treatment group and the control group at the specified percentage (10% here). The marketer compares the purchase rates of the two groups to check the effect of the popup. The other users do not take part in the comparison.

## New concepts

### Treatment group and control group

A treatment is an action whose effect is to be measured. Here, the treatment is showing a popup. To compare the effect of a popup, the delivery server divides users who match its delivery conditions into two groups. The treatment group is the set of users who are shown the popup, and the control group is the set of users who are not. The behavior of the control group represents how users behave when they are not shown the popup. Therefore, the control group is the baseline for comparison with the behavior of the treatment group. Users who do not take part in the comparison are not shown the popup either, but they are not in the control group, because they are not the baseline of the comparison. Each popup has its own treatment group and control group.

## Requirements

### Functional requirements

#### R1 For each popup, the delivery server accepts the choice between comparing the effect and delivering to every user.

The marketer chooses one of the two when registering a popup. To compare the effect, the marketer specifies the percentage of the treatment group as an integer from 1% to 50%. The percentage of the control group is the same as that of the treatment group, because, for the same number of users in the comparison, a difference is easiest to find when the two groups have the same number of users. At the upper limit of 50%, every user who matches the delivery conditions takes part in the comparison.

The more the marketer worries about a bad effect of a popup, the smaller the percentage on which the marketer can try it. However, a smaller percentage means fewer users in the comparison, so small differences are harder to find.

To deliver to every user, the marketer specifies no percentage. There is no control group, so the effect cannot be compared.

#### R2 The delivery server randomly assigns the users who match the delivery conditions of a popup whose effect is compared to the two groups, at the specified percentage.

If the marketer chose which users to put in which group, the two groups would differ in more than the popup. For example, if users who are likely to purchase gather in one group, the difference in purchase rates does not represent the effect of the popup. A user once assigned stays in the same group for that popup. A user who does not take part in the comparison also stays out of it. If the assignment changed, users who were in the control group would later be shown the popup, and the baseline would break. Logged-in users are assigned per user ID, so they are in the same group on the website and in the app.

#### R3 The website and the app show a popup whose effect is compared only to the users in the treatment group.

The website and the app do not show another popup on that page to users in the control group instead. If they did, the effect of the other popup would mix into the difference between the two groups. To users who do not take part in the comparison, by contrast, they show another popup whose delivery conditions match, as if the popup did not exist.

Table 1 shows an example of four users who matched the delivery conditions of a popup whose treatment group is 10%. Another popup whose delivery conditions all four users match is delivered on the same page.

| User | Group | Popup whose effect is compared | The other popup |
| --- | --- | --- | --- |
| u-1001 | Treatment group | Shown | Not shown |
| v-2c9d | Control group | Not shown | Not shown |
| v-7f3a | Not in the comparison | Not shown | Shown |
| u-2002 | Not in the comparison | Not shown | Shown |

u-1001 is not shown the other popup because at most one popup is shown per page. Even if v-2c9d matches the delivery conditions again the next day, v-2c9d stays in the control group, so the popup whose effect is compared is not shown.

#### R4 After the delivery starts, the delivery server does not accept changes to whether the effect is compared or to the percentage.

If a comparison were changed to delivery to every user midway, users who were in the control group would also be shown the popup, and the baseline would break. Changing only the percentage also leads to more wrong conclusions, when the marketer changes it after looking at intermediate results. For example, suppose that there is no real difference, and that the marketer raises the percentage from 1% to 50% only when the intermediate results show no difference. The share of wrong conclusions that there is a difference then rises from 5% to about 7%. Optimizely also recommends duplicating the experiment instead of changing the traffic allocation of a running experiment ([Optimizely](https://support.optimizely.com/hc/en-us/articles/4410283964301)). A marketer who wants another percentage, or wants to deliver to every user, registers a new popup with the same content.

#### R5 Among comparisons whose delivery periods overlap, the delivery server lets each user take part in only one.

If users were chosen separately for each popup, the same user would take part in several comparisons and see several popups. For example, suppose that three popups are each compared at 50%. Of the users who match the delivery conditions of all three and open a page three times or more, 50% would be shown two or more popups, and 12.5% all three. Therefore, the delivery server assigns different users to each comparison.

Each comparison is assigned twice the percentage of its treatment group. Table 2 shows an example in which three popups whose delivery periods overlap are each compared at 10%.

| Popup | Treatment group | Control group | Users assigned |
| --- | --- | --- | --- |
| A | 10% | 10% | 20% |
| B | 10% | 10% | 20% |
| C | 10% | 10% | 20% |
| Not in any comparison | | | 40% |

The percentage of another popup to compare in this period can be at most 20%, half of the remaining 40%. The delivery server does not accept a registration that makes the total exceed 100%, and shows the highest percentage that can be specified. Popups with different delivery conditions also count toward the total, because the delivery server cannot tell at the time of registration that no user matches both conditions. After the delivery period of a comparison ends, the users who took part in it can take part in the next one.

Popups delivered to every user are not part of this assignment, because they are shown to every user and the users cannot be divided.

## Out of scope

- Comparing several popups with different content
- A control group shared by several popups
- Measuring the long-term effect of a popup by not showing it to a part of the users after deciding to deliver it to every user
- Preventing several popups delivered to every user from being shown to the same user

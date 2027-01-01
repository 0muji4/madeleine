# PRD: Judging effectiveness

## Background

The marketer looks at the results page and decides whether to continue or stop a popup. This decision determines not only whether to show the popup to everyone but also the direction of the next popup to make. Therefore, the results the marketer uses for the decision need a reliability that keeps the marketer from mistaking a chance difference for an effect.

However, the current results page shows only the conversion rates of the two groups, so the marketer cannot check whether the difference between them arose from random variation. While there are few users, the conversion rates differ by random variation even when there is no real difference. A/B testing tools show confidence as a value that represents how unlikely it is that a difference arose by chance ([KARTE](https://support.karte.io/post/4BnXV8jneRrngE8lhWpbAW)). However, confidence has this reliability only when the marketer looks at it once, when the period decided in advance ends, and decides then. The marketer can open the results page many times during delivery and decide when the confidence becomes high. While there are few users, the confidence also goes up and down by random variation, so if the marketer checks many times, it becomes high by chance at one of those times. For example, suppose that 400 users a day join each of the treatment group and the control group of a popup whose conversion rates are both 10% with no real difference. If the marketer checks every day for 20 days, the share of popups whose confidence exceeds 95% at least once is 42%. If the marketer checks only once at the end, this share is 10%. In A/B testing, this error of deciding on intermediate results is called peeking ([MetricGate](https://metricgate.com/blogs/ja/ab-testing-common-mistakes/)).

Errors of the decision also arise from other causes than the number of checks. User behavior differs between weekdays and weekends, so the results of a few days are biased toward particular days of the week ([ITmedia](https://blogs.itmedia.co.jp/agile/2025/06/GTM100DAY_DAY86.html)). Also, when the users of only one group stop being counted, for example because of an SDK bug, a large difference arises between the numbers of users of two groups that were chosen at the same percentage. This state is called a sample ratio mismatch and shows that the comparison of conversion rates is biased ([Amplitude](https://amplitude.com/docs/feature-experiment/advanced-techniques/sample-ratio-mismatch)). This difference in numbers cannot be seen from the conversion rates of the two groups. Furthermore, if the marketer chooses the conversion event again after seeing the results, the marketer can pick an event that showed a difference as the effect. Like checking many times, this choice increases the chances of hitting a chance difference ([Spotify Confidence](https://confidence.spotify.com/glossary/primary-metric)).

In A/B testing, the basic practice is to decide the period and the number of users before collecting data, and to judge only once, when that period ends ([MetricGate](https://metricgate.com/blogs/ja/ab-testing-common-mistakes/)). With a period decided in advance, an experiment always ends at the decided time. To try the next popup on the same page or screen, the experiment of the previous popup needs to end, so an experiment that ends at the decided time also fixes the schedule for starting the next one. In this product, the marketer already decides the delivery period and the percentage of the treatment group when registering a popup. To solve this problem, the delivery server therefore shows a verdict only once, when the delivery period ends, tells the marketer about states that make the verdict wrong, and prevents choosing the conversion event again after seeing the results.

## Approach

During delivery, the delivery server shows only the numbers of users and the conversion rates of the two groups on the results page. When the delivery period and the conversion window have passed, the delivery server shows, only once, a verdict on whether the conversion rate of the treatment group is higher or lower than that of the control group. The marketer decides by looking at this verdict. The delivery server does not accept changes to the conversion event and the conversion window after delivery starts, so the marketer receives the verdict on the conversion event decided before delivery. Furthermore, when the numbers of users of the two groups differ by more than chance is likely to explain, the delivery server says so on the results page. Table 1 compares, for one popup, what is shown at each time the marketer opens the results page, currently and after this change. The popup is registered with a delivery period of 14 days, a conversion window of 7 days and a treatment group of 10%.

Table 1 What is shown at each time the marketer opens the results page

| When the marketer opens it | Currently | After this change |
| --- | --- | --- |
| Day 3 of delivery. There is no real difference, but the conversion rate of the treatment group is higher by random variation | Only the conversion rates are shown, and the marketer takes the difference as an effect | Only the numbers of users and the conversion rates are shown, with a note that the verdict appears after the delivery period and the conversion window have passed |
| Day 25 of delivery. The delivery period and the conversion window have passed | Only the conversion rates are shown | The verdict on whether the popup raised the conversion rate is shown |
| 60% of the users in the comparison entered the treatment group and 40% the control group | Only the conversion rates of the two groups are shown | The page says that the numbers of users of the two groups differ by more than chance is likely to explain |

## New concepts

### Verdict

A verdict is the conclusion on the difference in conversion rates between the treatment group and the control group, which the delivery server shows only once, after the delivery period and the conversion window have passed. A verdict is one of "raised", which means that one may conclude that the popup raised the conversion rate, "lowered", which means that one may conclude that the popup lowered it, and "no difference found", which means that one may conclude neither. "No difference found" does not mean that there is no difference, but that this number of users could not confirm one. When there is no real difference, the share of popups for which the delivery server shows "raised" or "lowered" does not exceed 5%. The delivery server shows the verdict only once, so the marketer can use the verdict as it is for the decision.

The 5% matches the 95% confidence that A/B testing tools use as the criterion for a conclusion ([AB Tasty](https://abtasty.com/blog/how-long-run-ab-test)).

## Requirements

### Functional requirements

#### R1 The delivery server shows the verdict after the delivery period and the conversion window have passed.

Users who matched the delivery conditions at the end of the delivery period can also convert within their conversion window. Therefore, the delivery server waits for the conversion window to pass after the end of the delivery period before showing the verdict. Until then, the delivery server shows only the numbers of users and the conversion rates of the two groups. A popup delivered to every user has nothing to compare with, so the delivery server shows no verdict for it.

#### R2 For a popup whose effect is compared, the delivery server accepts only delivery periods of 7 days or longer.

7 days is the shortest period that includes each day of the week once. With a delivery period shorter than 7 days, the users on which the verdict is based can be biased toward weekday-only or weekend-only users.

#### R3 The delivery server says on the results page that the numbers of users of the two groups differ by more than chance is likely to explain.

The numbers of users differ slightly by chance even between two groups chosen at random at the same percentage. Therefore, the delivery server says so only when the difference is so large that chance is unlikely to explain it. When the groups are really chosen at the same percentage, the share of popups for which it says so does not exceed 1%, however many times the marketer looks. 1% is the value that Amplitude uses to detect a sample ratio mismatch ([Amplitude](https://amplitude.com/docs/feature-experiment/troubleshooting/sample-ratio-mismatch)). A marketer who is told so does not use the verdict for a decision until finding the cause.

#### R4 For a popup whose effect is compared, the delivery server does not accept changes to the conversion event and the conversion window after delivery starts.

If the marketer could change the conversion event during or after delivery, the marketer could look for an event that shows a difference and get the verdict again. Then the share of popups for which "raised" or "lowered" is shown when there is no real difference would exceed 5%. Changing the conversion window also changes the users who converted, so it can be used for the same choice. A marketer who registered wrong values stops the popup and registers it again. A popup delivered to every user has no verdict, so the delivery server accepts changes during its delivery.

## Out of scope

- Estimating the delivery period or the percentage of the treatment group needed to confirm a difference
- Identifying the cause of a difference between the numbers of users of the two groups
- The verdict when the delivery period is changed during delivery

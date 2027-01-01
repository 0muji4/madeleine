# DD: Judging effectiveness

## Background

PRD: Judging effectiveness requires the delivery server to show the verdict after the delivery period and the conversion window have passed (R1). The verdict is one of "raised", which means that the popup raised the conversion rate, "lowered", which means that the popup lowered it, and "no difference found", which means that the difference between the conversion rates of the two groups could not be confirmed. When there is no real difference, the share of popups for which the delivery server shows "raised" or "lowered" does not exceed 5%. Also, for a popup whose effect is compared, the delivery server accepts only delivery periods of 7 days or longer (R2). Furthermore, the delivery server says that the numbers of users of the two groups differ by more than chance is likely to explain. The two groups are chosen at the same percentage, so this difference means that the ratio of the numbers of users has drifted from 1:1. When there is no real drift, the share of popups for which it says so does not exceed 1%, however many times the marketer looks (R3). For a popup whose effect is compared, the delivery server does not accept changes to the conversion event and the conversion window after delivery starts (R4).

The delivery server computes the verdict and the drift of the ratio from the numbers of users and of users who converted in each group, obtained in DD: Comparing effectiveness. The verdict has two conclusions that can be wrong, "raised" and "lowered", and the drift of the ratio is checked many times during delivery. That is, if the criterion of a test done once were applied as is to the verdict or to the drift of the ratio, the share of errors would exceed the limit of the PRD. The question this DD answers is how the delivery server computes each of them to keep wrong verdicts within 5% and wrong notices of a drift within 1%.

## Overview

Each time the marketer opens the results page, the delivery server shows the drift of the ratio and the verdict in this order:

1. The delivery server orders the users by the time they matched the delivery conditions and computes, at each point, a Bayes factor that supports the drift of the ratio from 1:1, from the numbers of users of the two groups. If the Bayes factor reached 100 at any point, the delivery server says that the ratio has drifted (Q2).
2. Until the conversion window and 72 hours have passed after the end of the delivery period, the delivery server shows the time at which it will show the verdict, in addition to the numbers of users and the conversion rates.
3. After that time, the delivery server computes, from the users of the whole delivery period, the probability that the conversion rate of the treatment group is higher than that of the control group. The delivery server shows that the popup "raised" the conversion rate if this probability is 97.5% or more, "lowered" if it is 2.5% or less, and "no difference found" otherwise (Q1).

In the example of Table 1 of PRD: Comparing effectiveness, 480 of 4,000 users converted in the treatment group and 400 of 4,000 users in the control group. The probability of this example is 99.8%, and the delivery server shows "raised". With the same conversion rates and 1,500 users in each group, the probability is 96.0%, and the delivery server shows "no difference found".

Of this design, two decisions have trade-offs between options:

- Thresholds of the verdict (Q1, R1): instead of giving 5% to each direction of the difference, the delivery server splits 5% into 2.5% for each of the two directions. In exchange for needing more users to show "raised", wrong verdicts stay within 5%.
- Detecting a drift of the ratio (Q2, R3): instead of a chi-squared test each time the page opens, the delivery server uses a sequential test. In exchange for needing more users to report a drift, wrong notices stay within 1% however many times the marketer looks.

## Q1 Thresholds of the verdict

R1 requires the share of popups for which "raised" or "lowered" is shown when there is no real difference to stay within 5% in total. The delivery server computes the probability that the conversion rate of the treatment group is higher than that of the control group, and splits this probability into the three verdicts with two thresholds. Therefore, the two thresholds determine the total of the errors in the two directions.

### Chosen design: Give 2.5% to each of the two directions

The delivery server shows "raised" if the probability is 97.5% or more, and "lowered" if it is 2.5% or less. When there is no real difference, the probability spreads almost evenly between 0 and 1. Therefore, "raised" and "lowered" are each shown wrongly at a share of about 2.5%, about 5% in total. Table 1 shows the computed share of wrong verdicts, for each number of users, for popups whose conversion rates are both 10% with no difference.

Table 1 The share of popups without a difference for which the delivery server showed "raised" or "lowered" (both conversion rates 10%)

| Users in each group | Chosen design (97.5% and 2.5%) | Rejected alternative (95% and 5%) |
| --- | --- | --- |
| 5,000 | 5.0% | 10.0% |
| 250 | 4.9% | 9.6% |
| 50 | 3.7% | 9.2% |

With few users, the uniform prior pulls the probability toward 50%, so the share of errors is smaller than 5%.

In exchange, for the same difference in conversion rates, the delivery server needs more users to show "raised". With the conversion rates of the example of the overview, a criterion of 95% would show "raised" with 1,500 users in each group. For the chosen design, by contrast, 1,500 users in each group are not enough, and 2,000 are.

### Rejected alternative: Give 5% to each direction

The delivery server could show "raised" if the probability is 95% or more, and "lowered" if it is 5% or less. GrowthBook gives 95% as a guide for judging a win and 5% for a loss. With this method, the example of 1,500 users in each group in the overview would also show "raised".

However, with this method, the errors in the two directions are each about 5%, about 10% in total. As Table 1 shows, the share of wrong verdicts for popups without a difference is 9.2% to 10.0%, which exceeds the 5% of R1.

Therefore, this DD adopts the chosen design, which meets R1.

## Q2 Detecting a drift of the ratio

R3 requires the share of popups for which a drift is reported when there is none to stay within 1%, however many times the marketer looks. The marketer opens the results page many times during delivery, so each time it opens, the delivery server checks the drift of the ratio with the numbers of users up to that time.

### Chosen design: Use a sequential test and report when the Bayes factor reaches 100

The delivery server computes the Bayes factor that compares the hypothesis that the control group is 50% of the users in the comparison with the hypothesis that its share spreads around 50%. When there is no drift, the probability that the Bayes factor reaches 100 at any point is at most 1/100, regardless of the number of checks (Ville's inequality). Therefore, the delivery server computes the Bayes factor at each point, in the order in which users matched the delivery conditions, and reports a drift if it reached 100 at any point. Amplitude also uses this sequential test (Lindon & Malek) with a criterion of 1%.

Table 2 shows the results of trying, 20,000 times, a popup whose two groups 500 users a day join in total. The marketer checks the results page once a day for 21 days.

Table 2 The share of popups with a reported drift, and the days until the report (500 users a day, 21 days, 20,000 times)

| Share of the control group among the users in the comparison | Value checked | Chosen design (sequential test) | Rejected alternative (chi-squared test each time) |
| --- | --- | --- | --- |
| 50% (no drift) | Share reported at least once | 0.7% | 6.2% |
| 45% | Average days until reported | 2.9 days | 2.0 days |
| 40% | Average days until reported | 1.1 days | 1.0 day |

In exchange, the chosen design needs more users than the rejected alternative to report a drift. When the share drifts to 45%, the chosen design reports it in 2.9 days on average and the rejected alternative in 2.0 days.

### Rejected alternative: Run a chi-squared test each time the page opens

The delivery server could run a chi-squared test with the numbers of users at that time each time the page opens, and report a drift if the p-value is below 0.01. When the ratio is checked only once, the chi-squared test is the usual way to detect a drift (Wikipedia). This method reports a drift with fewer users than the chosen design.

However, when the test is repeated, the share of popups whose p-value falls below 0.01 at least once without a drift grows with the number of checks. As Table 2 shows, checking every day for 21 days makes this share 6.2%, which exceeds the 1% of R3.

Therefore, this DD adopts the chosen design, which meets R3.

## Detailed design

### When to show the verdict

The delivery server starts showing the verdict when the conversion window and 72 hours have passed after the end of the delivery period. Users who matched the delivery conditions at the end of the delivery period can convert until the end of their conversion window. Also, the delivery server accepts events up to 72 hours after they occur, so an app that was offline sends events that occurred within the conversion window up to 72 hours later. After this time, no more events on which the verdict is based arrive. The delivery server computes the results from all events since the start of the delivery period (DD: Comparing effectiveness), so the verdict does not change even if it is computed each time the page opens.

### Computing the probability

The delivery server represents the conversion rate of each group by the beta distribution Beta(1 + users who converted, 1 + users who did not convert), obtained from a uniform prior and the numbers of users and of users who converted. The delivery server computes the probability that the conversion rate of the treatment group is higher with a closed form that adds as many terms as the number of users who converted (Evan Miller). GrowthBook and PostHog also show the same probability as Chance to Win.

### The Bayes factor of a drift of the ratio

Let x be the number of users of the control group up to a point, y the number of users of the treatment group, and n their total. The delivery server represents the spread of the share of the control group in the total by a beta distribution with mean 50% and concentration 100, and computes the following Bayes factor.

BF = [Γ(100) / Γ(100 + n)] × [Γ(50 + x) / Γ(50)] × [Γ(50 + y) / Γ(50)] ÷ 0.5^n

For example, if 160 of 400 users (40%) are in the control group, BF is 280, and the delivery server reports a drift. At 120 of 300 users, BF is 46, and it does not report one yet.

The concentration determines which size of drift is reported early. With a beta distribution of concentration 100, the standard deviation of the share is about 5 points. Under the conditions of Table 2, a drift from 50% to 40%, as in Table 1 of the PRD, is reported in 1.1 days on average. With 10,000, the default of the implementation of Lindon & Malek (ssrm), the standard deviation is about 0.5 points, and the same drift takes 3.8 days on average to report. With either concentration, wrong notices stay within 1% by Ville's inequality.

### Accepting registrations and changes

On the popup registration and edit pages, the delivery server rejects a delivery period shorter than 7 days for a popup whose effect is compared, and shows why it requires 7 days or longer. A popup delivered to every user has nothing to compare with, so the delivery server shows neither a verdict nor a drift of the ratio on its results page.

For a popup whose effect is compared, after the start of the delivery period, the delivery server makes the input fields of the conversion event and the conversion window read-only on the edit page and shows why. The delivery server also rejects requests that change these two under the same condition. Therefore, the verdict that the delivery server computes is always computed from the conversion event and the conversion window registered before delivery. After the time of the verdict, the delivery server does not accept changes to the delivery period either. If the marketer extended the delivery period after seeing the verdict, the delivery server would show another verdict that includes the added users, and the share of wrong verdicts would exceed 5%.

### Results page

Until the time of the verdict, the delivery server shows the time of the verdict in addition to the table and the difference in conversion rates decided in DD: Comparing effectiveness. After that time, the delivery server shows the verdict next to the difference in conversion rates. When it reports a drift of the ratio, the delivery server shows, above the table, that the numbers of users of the two groups differ by more than chance is likely to explain, and the share of each group.

## References

- GrowthBook, "[GrowthBook's Statistics](https://docs.growthbook.io/statistics/overview)", GrowthBook Docs
- PostHog, "[Bayesian statistics](https://posthog.com/docs/experiments/statistics-bayesian)", PostHog Docs
- Evan Miller, "[Formulas for Bayesian A/B Testing](https://www.evanmiller.org/bayesian-ab-testing.html)"
- Michael Lindon, Alan Malek, "[Anytime-Valid Inference for Multinomial Count Data](https://arxiv.org/abs/2011.03567)", arXiv:2011.03567
- Amplitude, "[Sample Ratio Mismatch](https://amplitude.com/docs/feature-experiment/troubleshooting/sample-ratio-mismatch)", Amplitude Docs
- Wikipedia, "[Sample ratio mismatch](https://en.wikipedia.org/wiki/Sample_ratio_mismatch)"

# DD: Judging effectiveness

## Background

PRD: Judging effectiveness requires the delivery server to show the verdict after the delivery period and the conversion window have passed (R1). The verdict is one of "raised", "lowered" and "no difference found", and when there is no real difference, the share of popups for which the delivery server shows "raised" or "lowered" does not exceed 5%. Also, for a popup whose control group percentage is greater than 0%, the delivery server accepts only delivery periods of 7 days or longer (R2). Furthermore, the delivery server says that the ratio of the numbers of users of the two groups has drifted from the registered percentage, and when there is no real drift, the share of popups for which it says so does not exceed 1%, however many times the marketer looks (R3). For a popup whose control group percentage is greater than 0%, the delivery server does not accept changes to the conversion event and the conversion window after delivery starts (R4).

The delivery server computes the verdict and the drift of the ratio from the numbers of users and of users who converted in each group, obtained in DD: Comparing effectiveness. The verdict has two conclusions that can be wrong, "raised" and "lowered", and the drift of the ratio is checked many times during delivery. That is, if the criterion of a test done once were applied as is to the verdict or to the drift of the ratio, the share of errors would exceed the limit of the PRD. The question this DD answers is how the delivery server computes each of them to keep wrong verdicts within 5% and wrong notices of a drift within 1%.

## Overview

The delivery server shows the drift of the ratio and the verdict in this order:

1. When the marketer opens the results page, the delivery server orders the users by the time they matched the delivery conditions and computes, at each point, a Bayes factor that supports the drift of the ratio from the registered percentage, from the numbers of users of the two groups. If the Bayes factor reached 100 at any point, the delivery server says that the ratio has drifted (Q2).
2. Until the conversion window and 72 hours have passed after the end of the delivery period, the delivery server shows the time at which it will show the verdict, in addition to the numbers of users and the conversion rates.
3. After that time, the delivery server computes, only once and from the users of the whole delivery period, the probability that the conversion rate of the shown group is higher than that of the control group. The verdict is "raised" if this probability is 97.5% or more, "lowered" if it is 2.5% or less, and "no difference found" otherwise (Q1). The delivery server stores the verdict and shows it on the results page.

In the example of Table 1 of PRD: Comparing effectiveness, 480 of 4,000 users converted in the shown group and 100 of 1,000 users in the control group. The probability of this example is 96.1%, and the delivery server shows "no difference found". With the same conversion rates and 5,200 and 1,300 users, the probability is 97.8%, and the delivery server shows "raised".

Of this design, two decisions have trade-offs between options:

- Thresholds of the verdict (Q1, R1): instead of giving 5% to each direction of the difference, the delivery server splits 5% into 2.5% for each of the two directions. In exchange for needing more users to show "raised", wrong verdicts stay within 5%.
- Detecting a drift of the ratio (Q2, R3): instead of a chi-squared test each time the page opens, the delivery server uses a sequential test. In exchange for needing more users to report a drift, wrong notices stay within 1% however many times the marketer looks.

## Q1 Thresholds of the verdict

R1 requires the share of popups for which "raised" or "lowered" is shown when there is no real difference to stay within 5% in total. The delivery server computes the probability that the conversion rate of the shown group is higher than that of the control group, and splits this probability into the three verdicts with two thresholds. Therefore, the two thresholds determine the total of the errors in the two directions.

### Chosen design: Give 2.5% to each of the two directions

The delivery server shows "raised" if the probability is 97.5% or more, and "lowered" if it is 2.5% or less. When there is no real difference, the probability spreads almost evenly between 0 and 1. Therefore, "raised" and "lowered" are each shown wrongly at a share of about 2.5%, about 5% in total. Table 1 shows the results of trying popups whose conversion rates are both 10% with no difference, 20,000 times for each number of users.

Table 1 The share of popups without a difference for which the delivery server showed "raised" or "lowered" (both conversion rates 10%, 20,000 times for each number of users)

| Shown group | Control group | Chosen design (97.5% and 2.5%) | Rejected alternative (95% and 5%) |
| --- | --- | --- | --- |
| 8,000 | 2,000 | 4.8% | 9.7% |
| 400 | 100 | 4.7% | 9.6% |
| 80 | 20 | 3.4% | 7.3% |

With few users, the uniform prior pulls the probability toward 50%, so the share of errors is smaller than 5%.

In exchange, for the same difference in conversion rates, the delivery server needs more users to show "raised". In the example of the overview, a criterion of 95% would show "raised" with 4,000 and 1,000 users. The chosen design, by contrast, needs 5,200 and 1,300 users.

### Rejected alternative: Give 5% to each direction

The delivery server could show "raised" if the probability is 95% or more, and "lowered" if it is 5% or less. GrowthBook gives 95% as a guide for judging a win and 5% for a loss. With this method, the example of the overview would also show "raised".

However, with this method, the errors in the two directions are each about 5%, about 10% in total. As Table 1 shows, the share of wrong verdicts for popups without a difference is 9.7%, which exceeds the 5% of R1.

Therefore, this DD adopts the chosen design, which meets R1.

## Q2 Detecting a drift of the ratio

R3 requires the share of popups for which a drift is reported when there is none to stay within 1%, however many times the marketer looks. The marketer opens the results page many times during delivery, so each time it opens, the delivery server checks the drift of the ratio with the numbers of users up to that time.

### Chosen design: Use a sequential test and report when the Bayes factor reaches 100

The delivery server computes the Bayes factor that compares the hypothesis that the share of the control group equals the registered value with the hypothesis that it spreads around the registered value. When there is no drift, the probability that the Bayes factor reaches 100 at any point is at most 1/100, regardless of the number of checks (Ville's inequality). Therefore, the delivery server computes the Bayes factor at each point, in the order in which users matched the delivery conditions, and reports a drift if it reached 100 at any point. Amplitude also uses this sequential test (Lindon & Malek) with a criterion of 1%.

Table 2 shows the results of trying, 20,000 times, a popup registered with a control group percentage of 20% that 500 users a day match. The marketer checks the results page once a day for 21 days.

Table 2 The share of popups with a reported drift, and the days until the report (registered control group percentage 20%, 500 users a day, 21 days, 20,000 times)

| Actual control group share | Value checked | Chosen design (sequential test) | Rejected alternative (chi-squared test each time) |
| --- | --- | --- | --- |
| 20% (no drift) | Share reported at least once | 0.24% | 6.8% |
| 25% | Average days until reported | 2.4 days | 1.6 days |
| 30% | Average days until reported | 1.1 days | 1.0 day |

In exchange, the chosen design needs more users than the rejected alternative to report a drift. When the share drifts to 25%, the chosen design reports it in 2.4 days on average and the rejected alternative in 1.6 days.

### Rejected alternative: Run a chi-squared test each time the page opens

The delivery server could run a chi-squared test with the numbers of users at that time each time the page opens, and report a drift if the p-value is below 0.01. When the ratio is checked only once, the chi-squared test is the usual way to detect a drift (Wikipedia). This method reports a drift with fewer users than the chosen design.

However, when the test is repeated, the share of popups whose p-value falls below 0.01 at least once without a drift grows with the number of checks. As Table 2 shows, checking every day for 21 days makes this share 6.8%, which exceeds the 1% of R3.

Therefore, this DD adopts the chosen design, which meets R3.

## Detailed design

### When to show the verdict

The delivery server starts showing the verdict when the conversion window and 72 hours have passed after the end of the delivery period. Users who matched the delivery conditions at the end of the delivery period can convert until the end of their conversion window. Also, the delivery server accepts events up to 72 hours after they occur, so an app that was offline sends events that occurred within the conversion window up to 72 hours later. After this time, no more events on which the verdict is based arrive.

### Storing the verdict

The delivery server computes the verdict only once, and stores it with the numbers of users and of users who converted in each group and the drift of the ratio. The results page uses the events within 2 months of their occurrence (DD: Comparing effectiveness), so if the delivery server computed the verdict each time the page opens, fewer users would be counted as days pass, and the verdict could change. At the time of the verdict, all events since the start of the delivery period remain (R4 of PRD: Comparing effectiveness), so the delivery server can compute the verdict from the whole delivery period.

Whether or not the marketer opens the results page, the delivery server looks every hour for popups that have passed the time of the verdict and have no verdict yet, and computes and stores their verdicts. It does the same when it starts, for the popups that passed the time of the verdict while it was stopped. The delivery server finishes this before it drops a monthly table. Therefore, even if the delivery server was stopped, it does not lose the events on which a verdict is based before computing the verdict.

### Computing the probability

The delivery server represents the conversion rate of each group by the beta distribution Beta(1 + users who converted, 1 + users who did not convert), obtained from a uniform prior and the numbers of users and of users who converted. The delivery server computes the probability that the conversion rate of the shown group is higher with a closed form that adds as many terms as the number of users who converted (Evan Miller). GrowthBook and PostHog also show the same probability as Chance to Win.

### The Bayes factor of a drift of the ratio

Let p be the registered control group share, x the number of users of the control group up to a point, y the number of users of the shown group, and n their total. The delivery server represents the spread of the share by a Dirichlet distribution with mean p and concentration 100, and computes the following Bayes factor.

BF = [Γ(100) / Γ(100 + n)] × [Γ(100p + x) / Γ(100p)] × [Γ(100(1 − p) + y) / Γ(100(1 − p))] ÷ [p^x × (1 − p)^y]

For example, with p = 0.2, if 90 of 300 users (30%) are in the control group, BF is 292, and the delivery server reports a drift. At 60 of 200 users, BF is 25, and it does not report one yet.

The concentration determines which size of drift is reported early. With a Dirichlet distribution of concentration 100, the standard deviation of the share is about 4 points around 20%, and a drift from 20% to 30%, as in Table 1 of the PRD, is reported in about 1 day. With 10,000, the default of the implementation of Lindon & Malek (ssrm), the standard deviation is about 0.4 points, and the same drift takes 3.1 days on average to report. With either concentration, wrong notices stay within 1% by Ville's inequality.

### Accepting registrations and changes

On the popup registration and edit pages, the delivery server rejects input with a control group percentage greater than 0% and a delivery period shorter than 7 days, and shows why it requires 7 days or longer. A popup whose control group percentage is 0% has nothing to compare with, so the delivery server shows neither a verdict nor a drift of the ratio on its results page.

For a popup whose control group percentage is greater than 0%, after the start of the delivery period, the delivery server makes the input fields of the conversion event and the conversion window read-only on the edit page and shows why. The delivery server also rejects requests that change these two under the same condition. Therefore, the verdict that the delivery server computes is always computed from the conversion event and the conversion window registered before delivery. After it stores the verdict, the delivery server does not accept changes to the delivery period either, because with a longer delivery period, the stored verdict would no longer represent the whole delivery period.

### Results page

Until it stores the verdict, the delivery server shows the time of the verdict in addition to the table and the difference in conversion rates decided in DD: Comparing effectiveness. After it stores the verdict, the delivery server shows the table and the difference in conversion rates from the stored numbers, and the verdict next to the difference. When it reports a drift of the ratio, the delivery server shows, above the table, that the ratio has drifted from the registered percentage and the share of the control group.

## References

- GrowthBook, "[GrowthBook's Statistics](https://docs.growthbook.io/statistics/overview)", GrowthBook Docs
- PostHog, "[Bayesian statistics](https://posthog.com/docs/experiments/statistics-bayesian)", PostHog Docs
- Evan Miller, "[Formulas for Bayesian A/B Testing](https://www.evanmiller.org/bayesian-ab-testing.html)"
- Michael Lindon, Alan Malek, "[Anytime-Valid Inference for Multinomial Count Data](https://arxiv.org/abs/2011.03567)", arXiv:2011.03567
- Amplitude, "[Sample Ratio Mismatch](https://amplitude.com/docs/feature-experiment/troubleshooting/sample-ratio-mismatch)", Amplitude Docs
- Wikipedia, "[Sample ratio mismatch](https://en.wikipedia.org/wiki/Sample_ratio_mismatch)"

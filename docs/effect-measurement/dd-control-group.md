# DD: Control groups

## Background

PRD: Control groups requires the delivery server to accept, for each popup, the registration of the ratio of users assigned to the control group (R1). The delivery server randomly assigns the users who match the delivery conditions to the control group at that ratio, and keeps a user once assigned in the same group for that popup (R2). The website and the app do not show the popup to users in the control group (R3). The approach of the PRD makes the only difference between the two groups whether they saw the popup. Then the difference in purchase rates between the two groups is the effect of the popup.

Currently, whether a user saw a popup affects two processes. First, for each triggering event, the delivery server decides the newest popup among those whose delivery conditions match, and the SDK shows at most one popup on a page. Second, the SDK sends popup_impression when it shows a popup, and the delivery server removes from the user's candidates the popups for which a popup_impression is recorded. If, when users in the control group are not shown a popup, these processes differ from those of the shown group, the difference between the two groups is no longer only whether they saw the popup.

The question this DD answers is how the delivery server decides and keeps a user's group, and where it stops showing the popup to users in the control group, so that the only difference between the two groups is whether they saw the popup.

## Overview

The delivery server and the SDK handle control groups in this order:

1. The marketer enters the control group ratio as an integer from 0% to 50% on the popup registration page.
2. After the delivery server decides, for a triggering event, the popup to return to a user, it reads the user's group from the assignment table. If the user is not assigned yet, the delivery server randomly decides the group at the registered ratio and stores it in the assignment table (Q1).
3. The delivery server returns the decision for that popup to users in the control group too, as it does for users in the shown group. It marks the decision for a user in the control group to say that the popup is not shown (Q2).
4. The SDK waits with a marked decision until the same time as any other decision. At that time, the SDK sends popup_holdout instead of rendering the popup.
5. The delivery server removes from the user's candidates the popups for which popup_impression or popup_holdout is recorded.

Table 1 shows an example of four users who matched the delivery conditions of a coupon popup whose control group ratio is 20%. The users and groups are the same as in Table 1 of the PRD.

| User | Group | Decision that the delivery server returns | Event that the SDK sends |
| --- | --- | --- | --- |
| u-1001 | Shown group | Unmarked decision | popup_impression |
| v-7f3a | Shown group | Unmarked decision | popup_impression |
| v-2c9d | Control group | Marked decision | popup_holdout |
| u-2002 | Shown group | Unmarked decision | popup_impression |

Of this design, two decisions have trade-offs between options:

- Keeping groups (Q1, R2): instead of computing the group from the IDs of the user and the popup, the delivery server stores assignments in a table. In exchange for writing a row the first time it decides for a user, the group of an assigned user does not change even when the marketer changes the ratio.
- Stopping the display (Q2, R3): instead of the delivery server not returning the decision to users in the control group, the SDK sends an event at the time of display. In exchange for one more event per user in the control group, the process that selects a popup and the process that removes it from the candidates are the same for both groups.

## Q1 Keeping groups

By R2, the delivery server needs to keep a user once assigned in the same group for that popup. The marketer can change the registered values on the popup edit page even after delivery has started. Therefore, the delivery server needs to keep the group of assigned users even after the marketer changes the control group ratio.

### Chosen design: Store assignments in a table

The delivery server stores the popup ID, the user's key, the group and the assignment time in the assignment table. Each time the delivery server decides the popup to return to a user, it looks up the table with that popup and the user's key. If there is no row, the delivery server puts the user in the control group when a random number from 0 up to 100 is smaller than the registered ratio, and writes the row.

When the marketer changes the ratio, the delivery server does not rewrite existing rows. Therefore, the groups of assigned users do not change, and the new ratio applies only to users assigned for the first time after the change.

In this design, the delivery server writes one row for each pair of a user and a popup the first time it decides for that pair. The number of rows in the table is the sum, over popups, of the numbers of users who matched the delivery conditions. The delivery server removes a popup from the candidates once the event of Q2 arrives, so it looks up the table for the same pair once in most cases.

### Rejected alternative: Compute the group from a hash of the user's key and the popup ID

Optimizely decides the group from the value that a hash function gives for the user ID and the experiment ID. The same input always gives the same value, so the delivery server can find the same group for requests from any device without a table. It needs no writes either.

However, in this design, changing the ratio changes the groups of assigned users. For example, suppose the delivery server maps the hash value to 0–99 and puts users below 20 in the control group. When the marketer raises the ratio from 20% to 30%, users with values from 20 to 29 move from the shown group to the control group. Some of these users have already seen the popup, which violates R2. When the ratio is lowered, users who were in the control group are later shown the popup. Optimizely also explains that changing the ratio during an experiment can reassign users to another group, and provides a separate mechanism that stores assignments (user profile service).

If the ratio could not be changed after delivery starts, a hash would also satisfy R2. In that case, however, the marketer could not lower the ratio after checking the effect to show the popup to more users.

Therefore, this DD adopts the chosen design, in which assignments do not change when the marketer changes the ratio.

## Q2 Stopping the display

By the approach of the PRD, everything other than not showing the popup to users in the control group (R3) needs to be the same for both groups. Whether a user saw a popup affects the process that selects the popup shown on a page and the process that removes shown popups from the candidates. For example, if only users in the control group see another popup instead of the coupon popup, the difference between the two groups is no longer the effect of the coupon.

### Chosen design: Return the decision with a mark, and the SDK sends popup_holdout at the time of display

The delivery server decides the popup for users in the control group by the same process as for the shown group, and returns that decision with a mark. The SDK waits with a marked decision until the time of display, like any other decision, and uses the one slot per page. At the time of display, the SDK sends popup_holdout with the popup ID instead of rendering the popup. The delivery server treats popup_holdout like popup_impression and removes that popup from the user's candidates.

In this design, the process that selects the popup, the waiting time and the time when the popup leaves the candidates are the same for both groups. For example, a popup without behavior conditions is shown 5 seconds after a page view. For users who leave the page within 5 seconds, no event is sent in either group, and the popup stays in the candidates at the next page view.

### Rejected alternative: The delivery server does not return the decision to users in the control group

If the delivery server did not return the popup decided for a user in the control group, the SDK would not change, and no events would be added. In that case, the delivery server needs to choose between returning the next popup whose delivery conditions match instead, and returning nothing.

If it returns the next popup, users in the control group see another popup in the situation in which users in the shown group see the coupon. The difference between the two groups becomes the difference between the coupon and the other popup. If it returns nothing, no popup_impression arrives for users in the control group, so the coupon popup stays in the candidates until the end of its delivery period. For these users, the coupon is selected every time, and other popups are never shown. Users in the shown group, by contrast, can see other popups after seeing the coupon. Either way, the difference between the two groups is no longer only whether they saw the popup.

If the delivery server left the same record as a shown popup at the time it does not return the decision, the problem of other popups would be avoided. However, the delivery server would record at the time of the decision, while popup_impression of the shown group is recorded at the time of display. Users who leave the page within 5 seconds would leave the candidates only in the control group, so the two groups would not be treated the same.

Therefore, this DD adopts the chosen design, which treats the two groups the same up to the time of display.

## Detailed design

### Registering the ratio

The delivery server adds an input field for the control group ratio to the popup registration and edit pages. The marketer enters an integer from 0 to 50. The ratio of popups registered before this feature is 0%. For popups whose ratio is 0%, the delivery server neither reads nor writes the assignment table. Therefore, decisions for existing popups do not get a single additional read or write.

### Assignment keys

The delivery server determines the user by the latest period of the visitor ID, as in the counting scope decided in DD: Linking user IDs. If the latest period has a user ID, the delivery server uses the user ID as the key. Therefore, a user who logs in with the same user ID on the website and in the app is in the same group. If there is no user ID, the delivery server uses the visitor ID as the key.

When a user assigned while not logged in logs in, the key changes from the visitor ID to the user ID. The period without a login is counted as a different user from the one after the login, so the delivery server assigns the user after the login anew.

### Concurrent assignments

Requests can arrive at the same time from several tabs of the same user. If two requests each drew a random number and wrote it, the two tabs could end up in different groups. Therefore, the delivery server writes a row only when there is none and reads the row again after writing. The row written first remains, so both requests return the same group.

### popup_holdout

popup_holdout has the popup ID in its event parameters, as popup_impression does. When the delivery server finds whether a popup was already shown, it searches for both popup_impression and popup_holdout. The SDK remembers, per tab, the popups for which it sent popup_holdout as it does for shown popups, and does not send it twice in the same tab.

## Out of scope

- Reassigning assigned users at the new ratio when the ratio changes
- Carrying the group assigned while not logged in over to the user after the login

## References

- Optimizely, "[How bucketing works](https://docs.developers.optimizely.com/feature-experimentation/docs/how-bucketing-works)", Optimizely Developer Documentation
- Optimizely, "[Ensure consistent user bucketing using a user profile service](https://docs.developers.optimizely.com/feature-experimentation/docs/ensure-consistent-visitor-bucketing)", Optimizely Developer Documentation

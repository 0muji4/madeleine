# DD: Control groups

## Background

PRD: Control groups requires the delivery server to accept, for each popup, the registration of the ratio of users assigned to the control group (R1). The delivery server randomly assigns the users who match the delivery conditions to the control group at that ratio, and keeps a user once assigned in the same group for that popup (R2). The website and the app do not show the popup to users in the control group (R3). The delivery server does not accept changes to the ratio after the delivery starts (R4). The approach of the PRD makes the only difference between the two groups whether they saw the popup. Then the difference in purchase rates between the two groups is the effect of the popup.

Currently, whether a user saw a popup affects two processes. First, for each triggering event, the delivery server decides the newest popup among those whose delivery conditions match, and the SDK shows at most one popup on a page. Second, the SDK sends popup_impression when it shows a popup. When the delivery server records popup_impression, it writes the pair of user and popup to the table of shown popups, and removes from the user's candidates the popups in that table. If, when users in the control group are not shown a popup, these processes differ from those of the shown group, the difference between the two groups is no longer only whether they saw the popup.

The question this DD answers is how the delivery server decides and keeps a user's group, and where it stops showing the popup to users in the control group, so that the only difference between the two groups is whether they saw the popup.

## Overview

The delivery server and the SDK handle control groups in this order:

1. The marketer enters the control group ratio as an integer from 0% to 50% on the popup registration page.
2. After the delivery server decides, for a triggering event, the popup to return to a user, it computes the user's group from a hash of the popup ID and the user's key (Q1).
3. The delivery server returns the decision for that popup to users in the control group too, as it does for users in the shown group. It marks the decision for a user in the control group to say that the popup is not shown (Q2).
4. The SDK waits with a marked decision until the same time as any other decision. At that time, the SDK sends popup_holdout instead of rendering the popup.
5. When the delivery server records either popup_impression or popup_holdout, it writes to the table of shown popups and removes that popup from the user's candidates.

Table 1 shows an example of four users who matched the delivery conditions of a coupon popup whose control group ratio is 20%. The users and groups are the same as in Table 1 of the PRD.

| User | Group | Decision that the delivery server returns | Event that the SDK sends |
| --- | --- | --- | --- |
| u-1001 | Shown group | Unmarked decision | popup_impression |
| v-7f3a | Shown group | Unmarked decision | popup_impression |
| v-2c9d | Control group | Marked decision | popup_holdout |
| u-2002 | Shown group | Unmarked decision | popup_impression |

Of this design, two decisions have trade-offs between options:

- Keeping groups (Q1, R2): instead of storing assignments in a table, the delivery server computes the group from a hash of the user's key and the popup ID. In exchange for the groups of assigned users changing if the ratio changes, decisions no longer read or write the database. The ratio does not change after the delivery starts (R4), so the groups of assigned users do not change.
- Stopping the display (Q2, R3): instead of the delivery server not returning the decision to users in the control group, the SDK sends an event at the time of display. In exchange for one more event per user in the control group, the process that selects a popup and the process that removes it from the candidates are the same for both groups.

## Q1 Keeping groups

By R2, the delivery server needs to keep a user once assigned in the same group for that popup. Requests from the same user can arrive at the same time from several devices or tabs. By R4, on the other hand, the ratio does not change after the delivery starts.

### Chosen design: Compute the group from a hash of the user's key and the popup ID

The delivery server computes the SHA-256 of the string that joins the popup ID and the user's key, and takes the first 8 bytes as an integer modulo 100 as a value from 0 to 99. The delivery server puts users whose value is smaller than the registered ratio in the control group. Optimizely also decides the group from the value that a hash function gives for the user ID and the experiment ID. The same input always gives the same value, so the delivery server returns the same group to requests from any device or tab. The ratio does not change after the delivery starts, so the groups of assigned users do not change either. The hash includes the popup ID, so a user's group is decided independently for each popup.

In this design, the delivery server computes a hash once per decision and does not read or write the database.

### Rejected alternative: Store assignments in a table

The delivery server could also decide the group with a random number the first time it decides for each pair of a user and a popup, and store it in an assignment table. Optimizely also provides a mechanism that stores assignments (user profile service). In this design, the delivery server does not rewrite existing rows even when the marketer changes the ratio, so the groups of assigned users do not change.

However, by R4, the ratio does not change after the delivery starts, so this advantage is never used. In exchange, the delivery server looks up the table each time it decides a popup with a control group, and writes a row for a new pair. If requests that arrive at the same time from several tabs each drew a random number and wrote it, the two tabs could end up in different groups, so the delivery server also needs to write only when there is no row and to read the row again after writing. Decisions happen at every triggering event, so this design adds reads and writes to a frequent process.

Therefore, this DD adopts the chosen design, which satisfies R2 without reading or writing the database.

## Q2 Stopping the display

By the approach of the PRD, everything other than not showing the popup to users in the control group (R3) needs to be the same for both groups. Whether a user saw a popup affects the process that selects the popup shown on a page and the process that removes shown popups from the candidates. For example, if only users in the control group see another popup instead of the coupon popup, the difference between the two groups is no longer the effect of the coupon.

### Chosen design: Return the decision with a mark, and the SDK sends popup_holdout at the time of display

The delivery server decides the popup for users in the control group by the same process as for the shown group, and returns that decision with a mark. The SDK waits with a marked decision until the time of display, like any other decision, and uses the one slot per page. At the time of display, the SDK sends popup_holdout with the popup ID instead of rendering the popup. The delivery server treats popup_holdout like popup_impression, writes it to the table of shown popups, and removes that popup from the user's candidates.

In this design, the process that selects the popup, the waiting time and the time when the popup leaves the candidates are the same for both groups. For example, a popup without behavior conditions is shown 5 seconds after a page view. For users who leave the page within 5 seconds, no event is sent in either group, and the popup stays in the candidates at the next page view.

On the devices of users in the control group, the app's SDK also loads the image and checks whether the screen where the triggering event occurred is still in front before it sends popup_holdout, as it does for the shown group. If the SDK sent popup_holdout when it received the decision, users who left the screen while the image loaded would drop out of the count of the shown group only. Users who leave a screen right away are less likely to purchase, so the purchase rate of the shown group would come out higher than it really is. In exchange, the devices of users in the control group also download images that are never shown.

### Rejected alternative: The delivery server does not return the decision to users in the control group

If the delivery server did not return the popup decided for a user in the control group, the SDK would not change, and no events would be added. In that case, the delivery server needs to choose between returning the next popup whose delivery conditions match instead, and returning nothing.

If it returns the next popup, users in the control group see another popup in the situation in which users in the shown group see the coupon. The difference between the two groups becomes the difference between the coupon and the other popup. If it returns nothing, no popup_impression arrives for users in the control group, so the coupon popup stays in the candidates until the end of its delivery period. For these users, the coupon is selected every time, and other popups are never shown. Users in the shown group, by contrast, can see other popups after seeing the coupon. Either way, the difference between the two groups is no longer only whether they saw the popup.

If the delivery server left the same record as a shown popup at the time it does not return the decision, the problem of other popups would be avoided. However, the delivery server would record at the time of the decision, while popup_impression of the shown group is recorded at the time of display. Users who leave the page within 5 seconds would leave the candidates only in the control group, so the two groups would not be treated the same.

Therefore, this DD adopts the chosen design, which treats the two groups the same up to the time of display.

## Detailed design

### Registering the ratio

The delivery server adds an input field for the control group ratio to the popup registration and edit pages. The marketer enters an integer from 0 to 50. The ratio of popups registered before this feature is 0%. For popups whose delivery period has started, the delivery server makes the ratio field of the edit page read-only and shows the reason. The delivery server also rejects requests that change the ratio under the same condition.

### Assignment keys

The delivery server determines the user by the latest period of the visitor ID, as in the counting scope decided in DD: Linking user IDs, because the popup is seen by the person who uses that browser at the time the delivery server accepts the request. If the latest period has a user ID, the delivery server uses the user ID as the key. Therefore, a user who logs in with the same user ID on the website and in the app is in the same group. If there is no user ID, the delivery server uses the visitor ID as the key. The delivery server reads the latest period in the query that finds the popups not yet shown, so it receives the user ID from that query too. Finding the key therefore adds no read of the database.

When a user whose group was computed while not logged in logs in, the key changes from the visitor ID to the user ID. The period without a login is counted as a different user from the one after the login, so the delivery server computes the group of the user after the login anew from the user ID.

### popup_holdout

popup_holdout has the popup ID in its event parameters, as popup_impression does. When the delivery server records popup_holdout, it writes to the table of shown popups as it does for popup_impression. Therefore, the process that finds whether a popup was already shown is the same for both groups. The SDK remembers, per tab, the popups for which it sent popup_holdout as it does for shown popups, and does not send it twice in the same tab.

## Out of scope

- Carrying the group assigned while not logged in over to the user after the login

## References

- Optimizely, "[How bucketing works](https://docs.developers.optimizely.com/feature-experimentation/docs/how-bucketing-works)", Optimizely Developer Documentation
- Optimizely, "[Ensure consistent user bucketing using a user profile service](https://docs.developers.optimizely.com/feature-experimentation/docs/ensure-consistent-visitor-bucketing)", Optimizely Developer Documentation

# DD: Control groups

## Background

PRD: Control groups requires the delivery server to accept, for each popup, the choice between comparing the effect and delivering to every user (R1). For a popup whose effect is compared, the marketer specifies the percentage of the treatment group, and the percentage of the control group is the same. The delivery server randomly assigns the users who match the delivery conditions to the two groups at that percentage, and keeps a user once assigned in the same group for that popup (R2). The website and the app show the popup only to users in the treatment group. They do not show another popup on that page to users in the control group either. To users who do not take part in the comparison, they show other popups, as if the popup did not exist (R3). After the delivery starts, the delivery server does not accept changes to whether the effect is compared or to the percentage (R4). Among comparisons whose delivery periods overlap, it lets each user take part in only one (R5). The approach of the PRD makes the only difference between the two groups whether they saw the popup. Then the difference in purchase rates between the two groups is the effect of the popup.

Currently, whether a user saw a popup affects two processes. First, for each triggering event, the delivery server decides the newest popup among those whose delivery conditions match, and the SDK shows at most one popup on a page. Second, the SDK sends popup_impression when it shows a popup. When the delivery server records popup_impression, it writes the pair of user and popup to the table of shown popups, and removes from the user's candidates the popups in that table. If, when users in the control group are not shown a popup, these processes differ from those of the treatment group, the difference between the two groups is no longer only whether they saw the popup.

This DD answers two questions. The first is how the delivery server decides and keeps a user's group while letting each user take part in only one comparison at a time. The second is where to stop showing the popup to users in the control group, so that the only difference between the two groups is whether they saw the popup.

## Overview

The delivery server and the SDK handle control groups in this order:

1. On the popup registration page, the marketer chooses whether to compare the effect or to deliver to every user. To compare the effect, the marketer enters the percentage of the treatment group as an integer from 1% to 50%. Of the values from 0 to 99, the delivery server reserves for the popup values that no other comparison with an overlapping delivery period uses (Q1).
2. When a triggering event arrives, the delivery server computes the user's value, from 0 to 99, from a hash of the user's key. Of the popups whose effect is compared, the delivery server removes from the candidates those that have not reserved this value, and decides the popup to return to the user from the remaining candidates. If the effect of that popup is compared, the delivery server computes the user's group from a hash of the popup ID and the user's key (Q1).
3. The delivery server returns the decision for that popup to users in the control group too, as it does for users in the treatment group. It marks the decision for a user in the control group to say that the popup is not shown (Q2).
4. The SDK waits with a marked decision until the same time as any other decision. At that time, the SDK sends popup_holdout instead of rendering the popup.
5. When the delivery server records either popup_impression or popup_holdout, it writes to the table of shown popups and removes that popup from the user's candidates.

Table 1 shows an example of four users who matched the delivery conditions of a popup whose treatment group is 10%. The users and groups are the same as in Table 1 of the PRD. Another popup whose delivery conditions all four users match is delivered on the same page. The event that the SDK sends has the ID of the popup in the decision.

| User | Group | Decision that the delivery server returns | Event that the SDK sends |
| --- | --- | --- | --- |
| u-1001 | Treatment group | Unmarked decision for the popup whose effect is compared | popup_impression |
| v-2c9d | Control group | Marked decision for the popup whose effect is compared | popup_holdout |
| v-7f3a | Not in the comparison | Unmarked decision for the other popup | popup_impression |
| u-2002 | Not in the comparison | Unmarked decision for the other popup | popup_impression |

Of this design, two decisions have trade-offs between options:

- Deciding the comparison and the group of a user (Q1, R2, R5): instead of choosing users separately for each popup, the delivery server divides one set of users among all comparisons. In exchange for an upper limit on the number of popups that can be compared at the same time, each user takes part in only one comparison at a time.
- Stopping the display (Q2, R3): instead of the delivery server not returning the decision to users in the control group, the SDK sends an event at the time of display. In exchange for one more event per user in the control group, the process that selects a popup and the process that removes it from the candidates are the same for both groups.

## Q1 Deciding the comparison and the group of a user

By R5, the delivery server needs to let each user take part in only one of the comparisons whose delivery periods overlap. By R2, it also needs to keep a user once assigned in the same group for that popup. Requests from the same user can arrive at the same time from several devices or tabs. By R4, on the other hand, the percentage does not change after the delivery starts.

### Chosen design: Decide the comparison from a hash of the user's key alone, and the group from a hash that adds the popup ID

The delivery server computes the SHA-256 of the user's key, and takes the first 8 bytes as an integer modulo 100 as the user's value. The value is one of 0 to 99, and is the same for every popup. When a popup whose effect is compared is registered with a treatment group of p%, it reserves 2p values. Two popups whose delivery periods overlap do not reserve the same value. The delivery server lets a user take part only in the comparison of the popup that has reserved the user's value. Each user has one value, so each user takes part in at most one comparison at a time.

For a user who takes part in a comparison, the delivery server computes the SHA-256 of the string that joins the popup ID and the user's key, and takes it as an integer in the same way. The user is in the treatment group if the integer modulo 2 is 0, and in the control group if it is 1. The delivery server does not divide the groups by the size of the value, because the next comparison uses the same values after a comparison ends. If it did, the users who saw the earlier popup could gather in one group of the next comparison. The effect of the earlier popup would then mix into the difference between the two groups of the next comparison. With the popup ID in the hash, about half of the users who saw the earlier popup enter each of the two groups of the next comparison.

The same input always gives the same value, so the delivery server returns the same group to requests from any device or tab. After the delivery starts, neither the percentage nor the reserved values change, so the groups of assigned users do not change either. Spotify also divides users with a hash shared by all experiments, chooses the participants of an experiment by these divisions, and then assigns the participants to groups at random ([Spotify](https://engineering.atspotify.com/2021/03/10/spotifys-new-experimentation-coordination-strategy/)).

In a prototype of the delivery server with this method, we registered comparisons A, B and C, each at 10% with overlapping delivery periods, and had 20,000 users open a page 6 times each. No user took part in two comparisons at the same time. Each group had 1,981 to 2,098 users. After the delivery period of A ended, we started a comparison D at 30%, which also uses the values of A. Of the 2,007 users who saw A and took part in D, 1,003 entered the treatment group and 1,004 the control group.

In this design, the delivery server does not read or write the database to find the comparison and the group of a user.

In exchange, the number of popups that can be compared at the same time has an upper limit: 5 comparisons at 10%, or only 1 at 50%.

### Rejected alternative: Decide both the comparison and the group from one hash that includes the popup ID

The delivery server could compute a value from 0 to 99 from a hash of the popup ID and the user's key, and put users whose value is smaller than p in the treatment group, and users whose value is p or more and smaller than 2p in the control group. In this design, popups do not need to reserve values, and the number of popups that can be compared at the same time has no upper limit.

However, in this design, a user's value differs for each popup, so the users who take part in a comparison are also chosen separately for each popup. In a prototype that compared three popups at 50% each and had 10,000 users open a page 4 times each, 4,996 users were shown two or more popups, and 1,219 of them all three. One user takes part in several comparisons, so this design does not meet R5.

### Rejected alternative: Store assignments in a table

The delivery server could also decide the group with a random number the first time it decides for each pair of a user and a popup, and store it in an assignment table. Optimizely also provides a mechanism that stores assignments (user profile service). In this design, the delivery server does not rewrite existing rows even when the marketer changes the percentage, so the groups of assigned users do not change.

However, by R4, the percentage does not change after the delivery starts, so this advantage is never used. In exchange, the delivery server looks up the table each time a popup whose effect is compared is among the candidates, and writes a row for a new pair. If requests that arrive at the same time from several tabs each drew a random number and wrote it, the two tabs could end up in different groups, so the delivery server also needs to write only when there is no row and to read the row again after writing. Decisions happen at every triggering event, so this design adds reads and writes to a frequent process.

Therefore, this DD adopts the chosen design, which satisfies R2 and R5 without reading or writing the database.

## Q2 Stopping the display

By the approach of the PRD, everything other than not showing the popup to users in the control group (R3) needs to be the same for both groups. Whether a user saw a popup affects the process that selects the popup shown on a page and the process that removes shown popups from the candidates. For example, if only users in the control group see another popup instead of the coupon popup, the difference between the two groups is no longer the effect of the coupon.

### Chosen design: Return the decision with a mark, and the SDK sends popup_holdout at the time of display

The delivery server decides the popup for users in the control group by the same process as for the treatment group, and returns that decision with a mark. The SDK waits with a marked decision until the time of display, like any other decision, and uses the one slot per page. At the time of display, the SDK sends popup_holdout with the popup ID instead of rendering the popup. The delivery server treats popup_holdout like popup_impression, writes it to the table of shown popups, and removes that popup from the user's candidates.

In this design, the process that selects the popup, the waiting time and the time when the popup leaves the candidates are the same for both groups. For example, a popup without behavior conditions is shown 5 seconds after a page view. For users who leave the page within 5 seconds, no event is sent in either group, and the popup stays in the candidates at the next page view.

On the devices of users in the control group, the app's SDK also loads the image and checks whether the screen where the triggering event occurred is still in front before it sends popup_holdout, as it does for the treatment group. If the SDK sent popup_holdout when it received the decision, users who left the screen while the image loaded would drop out of the count of the treatment group only. Users who leave a screen right away are less likely to purchase, so the purchase rate of the treatment group would come out higher than it really is. In exchange, the devices of users in the control group also download images that are never shown.

### Rejected alternative: The delivery server does not return the decision to users in the control group

If the delivery server did not return the popup decided for a user in the control group, the SDK would not change, and no events would be added. In that case, the delivery server needs to choose between returning the next popup whose delivery conditions match instead, and returning nothing.

If it returns the next popup, users in the control group see another popup in the situation in which users in the treatment group see the coupon. The difference between the two groups becomes the difference between the coupon and the other popup. If it returns nothing, no popup_impression arrives for users in the control group, so the coupon popup stays in the candidates until the end of its delivery period. For these users, the coupon is selected every time, and other popups are never shown. Users in the treatment group, by contrast, can see other popups after seeing the coupon. Either way, the difference between the two groups is no longer only whether they saw the popup.

If the delivery server left the same record as a shown popup at the time it does not return the decision, the problem of other popups would be avoided. However, the delivery server would record at the time of the decision, while popup_impression of the treatment group is recorded at the time of display. Users who leave the page within 5 seconds would leave the candidates only in the control group, so the two groups would not be treated the same.

Therefore, this DD adopts the chosen design, which treats the two groups the same up to the time of display.

## Detailed design

### Choosing the way of delivery and the percentage

The popup registration and edit pages have the choices "Compare the effect" and "Deliver to every user". When the marketer chooses "Compare the effect", an input field for the percentage of the treatment group appears. The marketer enters an integer from 1 to 50. From the entered percentage, the page computes and shows the percentage of the control group and that of the users who do not take part in the comparison.

The delivery server stores the percentage of the treatment group and the list of reserved values in columns of the popup, and leaves the two columns empty for a popup delivered to every user. The percentage of the control group is the same as that of the treatment group, so it is not stored.

For popups whose delivery period has started, the delivery server makes the choices and the percentage field of the edit page read-only and shows the reason. The delivery server also rejects requests that change either of them under the same condition.

### Reserving values

When a popup whose effect is compared is registered, the delivery server chooses as many values as the popup needs from those that no other popup with an overlapping delivery period has reserved. It first chooses values that were never used, and then the values whose last comparison ended the longest ago. If it always chose the same values, the users of the remaining values would never take part in a comparison.

When there are not enough values, the delivery server does not accept the registration, and shows the highest percentage that can be specified in that delivery period. So that several marketers who register at the same time do not reserve the same value, the delivery server runs only one reservation at a time. In a prototype that registered 12 comparisons at 10% at the same time, only 5 were accepted, and no value was reserved twice.

If the marketer changes the delivery period or the percentage before the delivery period starts, the delivery server reserves values again. After the start, changing the values would change the groups of users, so the delivery server keeps them. Therefore, when the new delivery period overlaps that of another popup that has reserved one of the same values, the delivery server does not accept the change.

### When to remove the popups of other comparisons

The delivery server removes the popups in whose comparison the user does not take part from the candidates before it checks delivery conditions. It does not check the behavior conditions of the removed popups, so it does not count events for them. The processing after the removal is the same as if the popup were not registered. Neither popup_impression nor popup_holdout of the popup arrives from users who do not take part in the comparison, so the results page does not count them.

### Assignment keys

The delivery server determines the user by the latest period of the visitor ID, as in the counting scope decided in DD: Linking user IDs, because the popup is seen by the person who uses that browser at the time the delivery server accepts the request. If the latest period has a user ID, the delivery server uses the user ID as the key. Therefore, a user who logs in with the same user ID on the website and in the app is in the same group. If there is no user ID, the delivery server uses the visitor ID as the key. The delivery server reads the latest period in the query that finds the popups not yet shown, so it receives the user ID from that query too. Finding the key therefore adds no read of the database.

When a user who took part in a comparison while not logged in logs in, the key changes from the visitor ID to the user ID. The period without a login is counted as a different user from the one after the login, so the delivery server finds the comparison and the group of the user after the login anew from the user ID.

### popup_holdout

popup_holdout has the popup ID in its event parameters, as popup_impression does. When the delivery server records popup_holdout, it writes to the table of shown popups as it does for popup_impression. Therefore, the process that finds whether a popup was already shown is the same for both groups. The SDK remembers, per tab, the popups for which it sent popup_holdout as it does for shown popups, and does not send it twice in the same tab.

## Out of scope

- Carrying the comparison and the group from before the login over to the user after the login

## References

- Spotify, "[Spotify's New Experimentation Coordination Strategy](https://engineering.atspotify.com/2021/03/10/spotifys-new-experimentation-coordination-strategy/)", Spotify Engineering
- Optimizely, "[Ensure consistent user bucketing using a user profile service](https://docs.developers.optimizely.com/feature-experimentation/docs/ensure-consistent-visitor-bucketing)", Optimizely Developer Documentation

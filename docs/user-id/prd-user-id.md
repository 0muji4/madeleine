# PRD: Linking user IDs

## Background

It is common for the same user to use a site on multiple devices. About 30% of the users who shopped online on a PC had viewed the product on a different mobile device before purchasing ([Criteo, 2017](https://netshop.impress.co.jp/node/4964)). Therefore, the marketer wants to decide which popup to show based also on the user's behavior on other devices. For example, the marketer shows a coupon when a user who added a product to the cart on a PC without purchasing it visits again on a smartphone the next day. However, this product identifies users by visitor ID. Visitor IDs differ for each browser, so behavior conditions over the past N days can count only the behaviors that occurred in the same browser. The cookies that Google Tag Manager (GTM) uses to keep behaviors are also separate for each browser. That is, both this product and GTM treat one browser as one user. For these reasons, the marketer cannot show users who switch devices while they continue to consider a purchase a message that matches their behavior on the previous device.

In addition, a marketer who receives an inquiry from a member, such as "the coupon does not appear", wants to check on the operator pages what the member did on the website. What the marketer can find in their organization's member information is the user ID of the member. However, the operator pages list visitor IDs, and the marketer does not know which visitor IDs belong to the member. Even if the marketer knew a visitor ID, the operator pages would show only the events that occurred in one browser. For these reasons, the marketer cannot check the behavior of the member who made the inquiry.

To solve these problems, this product links the user ID of a logged-in user to the visitor ID.

## Approach

A logged-in user has a user ID that the website assigned to each member. The user ID does not change even when the browser differs. Therefore, if the delivery server groups the visitor IDs with the same user ID as one user, the delivery server can also show the coupon to the user in the example above (Figure 1). The marketer can also check on one timeline what the member who made an inquiry did on a PC and on a smartphone.

![Figure 1 Current state compared with the state after linking user IDs](images/prd-user-id-1.png)

Figure 1: Current state compared with the state after linking user IDs. The figure shows a case in which the same member added a product to the cart on a PC on the previous day and logged in on a smartphone the next day. In the current state, the delivery server records the two visitor IDs as different users, so the smartphone user has 0 add\_to\_cart events, and the popup is not shown. After linking user IDs, the delivery server records the two visitor IDs linked to the same user ID as one user, so the delivery server counts the add\_to\_cart on the PC, and the popup is also shown on the smartphone.

## Requirements

### Functional requirements

#### R1 The delivery server accepts links between visitor IDs and user IDs.

Visitor IDs differ for each browser, so when the same member logs in on a PC and on a smartphone, two visitor IDs are linked to one user ID (Table 1).

| Visitor ID | Browser | User ID |
| --- | --- | --- |
| v-7f3a | Chrome on a PC | u-1001 |
| v-5e21 | Safari on a smartphone | u-1001 |

#### R2 The delivery server records the events of all visitor IDs linked to the same user ID as the events of one user.

These events include the events that occurred under that visitor ID before the link. A user sometimes browses products without logging in and logs in for the first time at the checkout step. If the delivery server excluded the behavior before the link, most of such a user's consideration would not be counted.

Because the delivery server records the events as one user, the delivery server counts the occurrences in behavior conditions per user ID. The rule that the delivery server shows the same popup to the same user only once also applies per user ID. In the example in Table 2, the delivery period of the popup starts at 2026-12-21 00:00. The condition for showing the popup is that add\_to\_cart occurred 1 or more times and purchase occurred at most 0 times in the past 1 day.

| Time | Visitor ID | What happened | Popup |
| --- | --- | --- | --- |
| 12-20 15:00 | v-7f3a (PC, logged in as u-1001) | add\_to\_cart | None (before the delivery period) |
| 12-21 10:00 | v-5e21 (smartphone) | Page view | Not shown (v-5e21 has 0 add\_to\_cart in the past 1 day) |
| 12-21 10:02 | v-5e21 | Logs in as u-1001 | Shown (u-1001 has 1 add\_to\_cart and 0 purchase in the past 1 day) |
| 12-21 20:00 | v-7f3a | Page view | Not shown (already shown to u-1001) |

#### R3 The delivery server records events that arrive after a logout, or after a login with a different user ID, as the events of a different user from before.

After a logout, another person may use the browser. If the link remained, the delivery server would count the next person's behavior as the previous member's behavior. A PC that a family shares is an example. In addition, a different user ID may arrive without a logout. This happens when a different member logs in after the login has expired. In this case too, for the same reason, the delivery server records the events that arrive afterwards as the events of a different user. The events that occurred before then remain the events of the previous user.

#### R4 The delivery server shows the events of the user with a specified user ID, in all browsers combined, from the newest.

These are the events that R2 and R3 determine to be the events of that user. The marketer specifies the user by choosing the user ID from the list. Therefore, the list shows, next to each visitor ID, the user ID of the user who used it. If multiple users used the same visitor ID, each user has a row. When the marketer chooses a visitor ID from the list, the delivery server shows the events of that visitor ID, as it does now. Table 3 shows an example in which the member in Table 2 logs out on the PC at 12-22 09:00, and a family member then views the website on the same PC.

| Specified ID | Events that the delivery server shows |
| --- | --- |
| u-1001 | The member's events on the PC (v-7f3a) and on the smartphone (v-5e21), including the page view at 12-21 10:00 before the login on v-5e21 |
| v-7f3a | All events on the PC (v-7f3a), both those of the member and those of the family member after the member logged out |

With each event, the delivery server also shows the visitor ID when the marketer specifies a user ID, and the user ID when the marketer specifies a visitor ID, so that the marketer can tell in which browser each event occurred and whose it is.

#### R5 The delivery server narrows the list to the users with a specified visitor ID or user ID.

The list holds about 1 million users even for one day, so the marketer cannot find one of them by eye. A marketer who received an inquiry from a member knows the user ID of that member. A user who is not logged in has only a visitor ID. Therefore, the marketer can specify either ID. Table 4 shows an example for the users in Table 3.

| Specified ID | Rows of the list |
| --- | --- |
| u-1001 | The member on the PC (v-7f3a) and the member on the smartphone (v-5e21) |
| v-7f3a | The member and the family member, who both used the PC (v-7f3a) |

## Out of scope

- Inferring from behavior or device information that a user who is not logged in is the same person as a user in another browser, and combining them
- Collecting events that occur in apps
- Combining two user IDs as one user
- Delivery conditions that use user attributes such as membership rank
- Finding a user by name or email address

# PRD: Popup priority

## Background

The marketer wants to deliver several popups with different purposes on the same website at the same time, and show the message that best fits the user at that moment. For example, since November the marketer has been delivering a popup that offers a coupon to users who added items to the cart but have not bought them. On November 28, the marketer registers a popup for the year-end sale from December 1 to 31, for all pages whose path starts with /. When a user with items in the cart opens a page, the marketer wants to show the coupon popup. For a user who hesitates to buy, a coupon encourages the purchase more than an announcement of the sale. However, when several popups match the delivery conditions, the delivery server currently chooses the one with the newest registration time. This rule assumes that a popup newly registered for the same page replaces the older popup. In the example, where popups with different purposes are delivered at the same time, this assumption does not hold. Therefore, the user with items in the cart is also shown the newer year-end sale popup. The coupon popup moves to the next page, and a user who leaves after one page never sees it. If the marketer copies the coupon popup and registers it again, that popup becomes the newest. With this method, the comparison of effects is split per copy, and the order changes each time another popup is registered. A popup with days before showing again also becomes a candidate again, each time the days pass, on the same pages as the popups registered after it. In Leanplum, when several messages are eligible for display by the same trigger, the SDK shows the message with the highest priority ([Leanplum](https://docs.leanplum.com/docs/in-app-message-prioritization)). In WebEngage as well, the marketer can set the priority of several campaigns that target the same users ([WebEngage](https://knowledgebase.webengage.com/docs/inapp-notification-faq)). To solve this problem, the product lets the marketer set a priority for each popup.

## Approach

Among the popups that match the delivery conditions and have not been shown yet, the delivery server chooses the one with the highest priority. Among popups with the same priority, the delivery server chooses the one with the newest registration time, as before. Therefore, the marketer only needs to raise the priority of the popup that should be shown before the others (Figure 1). The marketer can decide the order of display without registering popups again.

![Figure 1 Comparison of the popup shown currently and with priorities](images/prd-priority-1.svg)

Figure 1: Comparison of the popup shown currently and with priorities. A user with items in the cart opens a page on 12-05, and two popups, the coupon and the year-end sale, match the delivery conditions. The highlighted box is the popup shown on that page. Currently, the delivery server chooses the year-end sale popup, whose registration time is newer. With priorities, the delivery server chooses the coupon popup, whose priority is higher. The popup that was not shown becomes a candidate again on the next page.

## New concepts

### Priority

The priority is a level of each popup that determines which popup the delivery server chooses when several popups match the delivery conditions on one page. The marketer raises the priority of a popup that should be shown before the others, and lowers the priority of a popup that should be shown only when there is nothing else to show.

## Requirements

### Functional requirements

#### R1 The delivery server accepts, for each popup, the registration of a priority.

The priority has three levels, "high", "medium", and "low", and is "medium" when the marketer does not choose one. The popups registered so far also get "medium", so the same popups are shown as before. Each level expresses the marketer's intent by itself. "High" means that the popup should be shown before the others, "medium" that it should be shown as usual, and "low" that it should be shown only when there is nothing else to show. Therefore, the marketer can decide the level by looking only at the purpose of the popup. With numbers as ranks, a number has no meaning by itself, and the order is decided only by comparing it with the numbers of other popups. Then, each time the marketer registers a popup, the marketer needs to check the numbers of all popups that can compete with it. With a single ordering of all popups, the marketer needs to decide the order even against popups whose target pages and delivery periods never overlap.

Table 1 shows an example registration of the two popups in the example in the background. The table omits the template fields.

| Setting | Coupon popup | Year-end sale popup |
| --- | --- | --- |
| Target page | Pages whose path starts with / (prefix match) | Pages whose path starts with / (prefix match) |
| Behavior conditions | In the past 1 day, add_to_cart at least 1 time and purchase less than 1 time | None |
| Delivery period | 2026-11-01 00:00 – 2027-01-31 23:59 | 2026-12-01 00:00 – 2026-12-31 23:59 |
| Priority | High | Medium |

#### R2 When several popups that have not been shown match the delivery conditions, the delivery server chooses the one with the highest priority.

Among popups with the same priority, the delivery server chooses the one with the newest registration time, as before. A popup that was not chosen does not become shown, so it becomes a candidate again on the next page. The rule that at most one popup is shown per page and the days before showing again apply as they are. When the user is in the control group of the popup that the delivery server chose, the website and the app show nothing on that page, as before. As a result, the control group and the treatment group differ only in whether they saw that popup.

Table 2 shows an example after a free shipping popup with "medium" priority for the same pages is added on December 10 to the two popups in Table 1.

| User who opens a page on December 15 | Popups that match the delivery conditions | Popup shown |
| --- | --- | --- |
| Has items in the cart and has not bought them | Coupon (high), year-end sale (medium), free shipping (medium) | Coupon (the highest priority) |
| Has no items in the cart | Year-end sale (medium), free shipping (medium) | Free shipping (same priority, so the newer registration) |
| The user in the row above opens the next page | Year-end sale (medium) | Year-end sale |

## Out of scope

- Showing several popups one after another on one page
- Holding back another popup on the page right after a popup was shown (an interval between popups)

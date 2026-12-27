# PRD: Displaying popups

## Background

While a popup is shown, it covers part of the page. The user cannot interact with the covered part. Therefore, whether the user can keep using the site depends on how often, how many, and when the website shows popups. Marketers want to deliver a message to the users who need it. At the same time, they do not want to interfere with those users' use of the site. However, if the website shows a popup every time the delivery conditions match, it interferes with the user's use of the site. If users have to close the same message every time they move to another page, they find it hard to keep using the site. If the website shows all of several popups that match the same page, the popups cover most of the page. Also, if a popup covers the page right after the user opens it, the user cannot immediately see the content they wanted to see. Google also lowers the ranking of pages whose content is not accessible right after a user arrives from mobile search results ([Google](https://developers.google.com/search/blog/2016/08/helping-users-easily-access-content-on?hl=ja)). To solve this problem, the website decides how often, how many, and when to show popups, and shows popups to users who match the delivery conditions.

## Approach

The website receives the popup to show from the delivery server through the SDK, and shows it over the page. Figure 1 shows when popups are shown when a user who matches the delivery conditions opens two pages in a row.

![Figure 1: Comparison of display timing and frequency](images/prd-display-1.svg)

Figure 1: Comparison of displays when a user who matches the delivery conditions opens /items/123 and then /items/456. The top row shows the case of showing immediately on every page open, and the bottom row shows the state after implementation. In the top row, the popup covers the page right after opening, twice. In the bottom row, the website shows the popup only once, 5 seconds after the page opens, and does not show the already-shown popup on the next page.

## Requirements

### Functional requirements

#### R1 The website shows a popup to users who match its delivery conditions.

A user who matches the delivery conditions is a user who opened a target page during the delivery period. Marketers use delivery conditions to narrow the users who see a popup down to the users whom the message is for. For example, the year-end sale popup is a message for users who are viewing product pages, so the website does not show it on the cart page.

Table 1 shows an example in which three users open pages after the year-end sale popup is registered. The target page of this popup is pages whose path starts with /items/ (prefix match), and the delivery period is 2026-12-20 00:00 to 2026-12-31 23:59.

| Visitor ID | Page opened | Time | Popup shown |
| --- | --- | --- | --- |
| v-7f3a | /items/123 | 2026-12-21 10:00 | Year-end sale popup |
| v-2c9d | /cart | 2026-12-21 10:05 | None (does not match the target page) |
| v-9e11 | /items/123 | 2027-01-02 09:00 | None (the delivery period has ended) |

#### R2 The website shows the same popup to the same user only once.

Once the website has shown a popup to a user, it does not show the same popup to that user on later visits, regardless of whether the user closed it. A popup covers part of the page. Therefore, if the website also showed the popup when v-7f3a in Table 1 next opens /items/456, v-7f3a would find it hard to keep using the site. The website identifies users by visitor ID. When the browser is set not to keep stored data such as cookies, a new visitor ID is issued every time a page opens, so the website may show the same popup again.

#### R3 The website shows at most one popup per page.

When multiple popups match the delivery conditions and have not been shown yet, the website shows the one with the newest registration time. This is because showing all of them would let the popups cover most of the page. The website picks the newest one because a marketer who registers a new popup for the same page wants it shown instead of the older one.

#### R4 The website shows a popup 5 seconds after the page opens.

If a popup covers the page right after the page opens, the user cannot immediately see the content they wanted to see, and finds this unpleasant. On the other hand, popups shown after a delay perform better than popups shown when the page loads. The difference due to the length of the delay is too small to measure ([Popupsmart](https://popupsmart.com/blog/popup-timing)). Therefore, the website waits the same 5 seconds before it shows any popup. The delay is not a field that marketers set for each popup, because the length of the delay hardly changes the results. 5 seconds is on the short side of delay values, so the popup also reaches users who stay on a page only briefly. If the user moves to another page within 5 seconds, the website counts 5 seconds again on the new page.

Note that the scroll percentage can also serve as the trigger for display. However, the popup would never be shown on short pages that cannot be scrolled, so R1 could not be satisfied.

#### R5 The website sends popup display, click, and close actions in a form that identifies which popup each action is for.

The sent actions are recorded as events, like page views and custom events. Marketers check the number of displays and clicks of each popup in the live view (a screen that shows the number of users on the site and the number of events by event name), and decide whether to continue, stop, or revise the popup.

### Non-functional requirements

#### N1 The website switches what it shows within 1 minute after a popup is registered or changed, or after a delivery period starts or ends.

If the end of a delivery period is reflected late, users keep seeing the message for a sale that has ended. Marketers specify delivery periods to the minute, so the website also switches what it shows within 1 minute.

#### N2 The website shows pages as usual and accepts interactions even when the delivery server is down or responds slowly.

In this case, the website does not need to show popups. This is because if page display is delayed in order to receive popups, even users who are not targets of a popup are affected.

## Out of scope

- Showing a popup to the same user only once across multiple browsers
- Comparing users who were shown a popup with users who were not

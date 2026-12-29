# PRD: In-session delivery conditions

## Background

On e-commerce sites, about 70% of users who add a product to their cart leave the site without completing the purchase ([Salesforce](https://www.salesforce.com/jp/commerce/cart-abandonment/)). Once users leave the site, the marketer cannot show them guidance on the site. Therefore, the marketer wants to read hesitation from the behavior that a user performed in the current session and show a popup within that session. For example, the marketer shows a coupon to a user who viewed product pages 3 or more times in this session but has not yet added a product to the cart. However, the delivery conditions of this product are currently two: the target page and the delivery period, and the marketer cannot specify this condition. In Google Tag Manager (GTM) as well, built-in triggers can use only behavior within the displayed page as a condition ([Google](https://support.google.com/tagmanager/answer/7679410?hl=ja)). To use behavior across pages as a condition, someone must write JavaScript in a Custom HTML tag that records the behavior and stores it in a cookie ([Portent](https://portent.com/blog/analytics/how-to-implement-cookie-exceptions-and-triggers-in-gtm.htm)). That is, each time the marketer targets popups by in-session behavior, an engineer must do work. For these reasons, the marketer cannot try guidance for hesitating users when the marketer thinks of it. To solve this problem, the product adds the number of events that occurred in this session to the delivery conditions.

## Approach

This product records each user's events on the delivery server. Therefore, if the delivery conditions include the number of events that occurred in this session, the marketer can set the condition in the example above without writing code (Figure 1).

![Figure 1 Comparison of the current state and the state after the change](images/prd-in-session-1.png)

Figure 1: Comparison of the current state and the state after the change. The top row shows the current state, and the bottom row shows the state after the change. Currently, the delivery server decides whether to show a popup based only on the target page and the delivery period, and the SDK shows the popup when the user opens a page. After the change, the marketer also registers behavior conditions on the delivery server, and the SDK shows the popup right after the user meets the conditions.

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration of behavior conditions as delivery conditions of a popup.

A behavior condition consists of three parts: an event name, a count, and "at least" or "fewer than". For page views, the marketer specifies a URL path and a match type (exact match or prefix match) instead of an event name. For example, "add\_to\_cart, 1 time, fewer than" represents the condition that add\_to\_cart occurred fewer than 1 time in this session. "At least 1 time" represents something the user did in this session, and "fewer than 1 time" represents something the user has not done yet, so the product does not need a separate condition for something the user has not done. In addition, the marketer can represent "exactly N times" by requiring both "at least N times" and "fewer than N+1 times", so the product does not need an equality operator either.

#### R2 The delivery server accepts the registration of behavior conditions divided into shared conditions and "or" groups.

Often, one behavior condition cannot express the users to whom the marketer wants to show a popup. For example, suppose that the marketer wants to show a coupon to users who have not added a product to the cart and who either viewed product pages 3 or more times or searched 2 or more times. Expressing these users takes both a condition that is always required and conditions of which any one is enough.

Therefore, the marketer registers behavior conditions in the audience of the popup. The audience is the set of conditions that determines the users to whom a popup is shown. The marketer lists the conditions, one per row, in either of the following places.

- **Shared conditions** hold the conditions required of every user to whom the popup is shown.
- **"Or" groups** hold the conditions that can differ from user to user. The marketer can create several groups, and a user needs to match only one of them.

Both in the shared conditions and in one group, a user must meet all the rows listed there. Without groups, the shared conditions alone determine the audience. In the example above, the marketer puts "add\_to\_cart fewer than 1 time" in the shared conditions, "at least 3 page views of pages whose path starts with /items/" in the first group, and "search at least 2 times" in the second group. Without shared conditions, the marketer would have to write "add\_to\_cart fewer than 1 time" in both groups, and if the marketer forgot it in one of them, the coupon would also be shown to users who added a product to the cart.

The delivery server does not accept a registration that puts groups inside a group. Any combination of conditions can be rewritten as sets of conditions that are all required, joined by "or", so one level of groups is enough. The product also does not let the marketer build an expression by choosing AND and OR and enclosing them in parentheses. In an experiment with 13 children and 20 adults, the participants ignored the parentheses in 39% of the conditions that had them. In tasks to write conditions, 85% of the answers were correct with expressions, and 94% were correct when the participants arranged the conditions in frames ([Pane and Myers](https://ppig.org/files/2000-PPIG-12th-pane.pdf)).

Table 1 shows an example registration of the condition in the example in the background. The table omits the template fields.

| Setting | Value |
| --- | --- |
| Target page | Pages whose path starts with /items/ (prefix match) |
| Delivery period | 2026-12-20 00:00 – 2026-12-31 23:59 |
| Shared conditions (row 1) | At least 3 page views of pages whose path starts with /items/ |
| Shared conditions (row 2) | add\_to\_cart fewer than 1 time |

#### R3 The website shows the popup on the displayed page at the moment the user meets the behavior conditions.

To show the popup, the user must also meet the target page and delivery period conditions. The existing rules also apply as they are: the website shows the same popup to the same user only once, and shows at most one popup on one page. The opportunity to guide a hesitating user is while the user is hesitating. If the website waits until the next page opens to show the popup, users who leave the site on the page where they met the conditions never see it.

Table 2 shows an example in which two users open pages on the same day during the delivery period of the popup in Table 1.

| Visitor ID | Time | Event that occurred | Popup |
| --- | --- | --- | --- |
| v-7f3a | 10:00 | Page view of /items/101 | None (1 page view) |
| v-7f3a | 10:01 | Page view of /items/102 | None (2 page views) |
| v-7f3a | 10:02 | Page view of /items/103 | Shown (3 page views, add\_to\_cart 0 times) |
| v-2c9d | 10:10 | Page view of /items/101 | None (1 page view) |
| v-2c9d | 10:11 | add\_to\_cart | None (add\_to\_cart 1 time) |
| v-2c9d | 10:12 | Page view of /items/102 | None (2 page views) |
| v-2c9d | 10:13 | Page view of /items/103 | None (3 page views, add\_to\_cart 1 time) |

#### R4 The operator pages show the audience as a sentence.

If the marketer puts a condition in the wrong place, the popup is shown to users whom the marketer did not intend. Therefore, the operator pages show the audience that the marketer entered as a sentence, such as "Users who had add\_to\_cart fewer than 1 time in this session, and either who had at least 3 page views of paths starting with /items/ in this session, or who had search at least 2 times in this session". The marketer can read this sentence before registering the popup and check that the audience is the intended one. The operator pages show the same sentence in the list of registered popups.

### Non-functional requirements

#### N1 The website shows the popup within 1 second after the user meets the behavior conditions.

1 second is the approximate upper limit at which the user's flow of thought stays uninterrupted while the user waits for a response to an action ([Nielsen Norman Group](https://www.nngroup.com/articles/response-times-3-important-limits/)). If the popup appears later than this, the user has already moved on to the next action, and the popup interrupts that action.

## Out of scope

- Behavior conditions that use the values of event parameters
- Behavior conditions that use the order of actions
- Behavior conditions that use behavior in previous sessions

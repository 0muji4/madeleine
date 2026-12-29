# PRD: Behavior conditions on event parameter values

## Background

The marketer wants to change the content of a popup to match the products that a user showed interest in. For example, the marketer shows a sneaker coupon to users who added sneakers costing 10,000 yen or more to the cart in the past 7 days and have not purchased them yet. However, the delivery server currently counts behavior conditions per event name. Therefore, the delivery server counts the add\_to\_cart of a user who added a T-shirt to the cart as the same one time, and the marketer cannot specify this condition. If the website sends a different event name for each product category (such as add\_to\_cart\_sneakers), the delivery server can count the categories separately. With this method, each time the marketer thinks of a sandal coupon, an engineer must add code that sends add\_to\_cart\_sandals. In addition, event names cannot separate ranges of numbers such as prices. For these reasons, even when the marketer thinks of guidance that matches the products a user showed interest in, the marketer cannot try it. In Google Analytics, engineers attach event parameters to events, which identify the details of an event, such as the product that was added to the cart ([Google](https://support.google.com/analytics/answer/13675006?hl=ja)). To solve this problem, the product lets behavior conditions also specify the values of event parameters.

## Approach

The website sends the event parameters that engineers attached to events to the delivery server, and the delivery server records their values together with the events. Therefore, if the delivery server narrows the events that a behavior condition counts by the values of event parameters, the marketer can set the condition in the example above without writing code (Figure 1). The engineers' work is done once, by attaching category and price to add\_to\_cart. After that, by just changing the parameter values, the marketer can use a condition of the same form for a sandal coupon or a coupon for products of 5,000 yen or more.

![Figure 1 Comparison of the current state and the state after the change](images/prd-event-parameters-1.svg)

Figure 1: Comparison of the current state and the state after the change. The figure lines up the three add\_to\_cart events that one user sent in the past 7 days, with their category and price values. The colored boxes are the events that the delivery server counts for the behavior condition. Currently, the delivery server counts all three. After the change, the delivery server counts only the events whose category is sneakers and whose price is 10000 or more.

## Requirements

### Functional requirements

#### R1 The delivery server accepts, for each behavior condition, the registration of event parameter conditions.

An event parameter condition consists of the name of a parameter and how to compare its value. The marketer registers a condition with one of the comparisons in Table 1, according to the type of the value.

| Type of value | What the marketer registers | When an event meets the condition |
| --- | --- | --- |
| String | Either "is one of" or "is none of", and a list of values | For "is one of", the event's value exactly matches one of the values in the list. For "is none of", it matches none of them |
| Number | One of "at least", "at most", "greater than", and "less than", and a number | The event's value and the registered number meet the comparison |
| Boolean | true or false | The event's value matches the registered value |
| Any type | "Has no value" | The event has no parameter with that name |

With "is none of", the marketer does not have to list every other category to count the events that added a product other than sneakers to the cart. Besides strings, a list of values can also hold "no value". When the list holds only sneakers, an event without category also meets "is none of". When the list holds sneakers and "no value", only the events whose category has a value other than sneakers meet it.

There are four comparisons for numbers so that the marketer can choose, at both ends, whether the boundary is included. The marketer often registers a round number such as 10000 as the boundary, and the event's value often matches the boundary, as with a product whose price is exactly 10,000 yen. The delivery server compares integers and decimals as numbers without distinguishing them.

When the type of the event's value differs from the condition, the value matches none of the strings in a list and does not meet a number or boolean condition. The same applies when the event has no parameter with that name.

#### R2 The delivery server counts, as the count of a behavior condition, only the events that meet all of its event parameter conditions.

When the marketer registers multiple event parameter conditions for one behavior condition, the delivery server counts only the events that meet all of them. To count events in which one parameter matches any of several values, the marketer registers a list of values. Therefore, one combination, "all", is enough. The count, "at least" or "fewer than", and the period over which it counts are the same as for the existing behavior conditions.

Table 2 shows an example registration of the condition in the example in the background. The table omits the template fields, the target page, and the delivery period.

| Setting | Value |
| --- | --- |
| Shared conditions (row 1) | add\_to\_cart (category is sneakers, price is at least 10000) at least 1 time in the past 7 days |
| Shared conditions (row 2) | purchase fewer than 1 time in the past 7 days |

Table 3 shows an example in which three users open a page at 2026-12-21 10:00 during the delivery period of the popup in Table 2. None of the three made a purchase in the past 7 days.

| Visitor ID | Earlier events | Popup |
| --- | --- | --- |
| v-7f3a | 12-18 15:00 add\_to\_cart (category: sneakers, price: 10000) | Shown (price is exactly 10000, which meets at least 10000) |
| v-2c9d | 12-18 15:00 add\_to\_cart (category: sneakers, price: 8000) | Not shown (price is less than 10000) |
| v-91be | 12-18 15:00 add\_to\_cart (category: tshirts, price: 12000) | Not shown (category is not sneakers) |

## Out of scope

- Conditions that use the event parameters of page views
- Comparisons by partial match, prefix match, or regular expression of strings
- Combining conditions on different parameters with "any" within one behavior condition
- Showing the names of recorded event parameters as candidates on the registration page

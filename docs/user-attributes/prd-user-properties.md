# PRD: Delivery conditions on user properties

## Background

The website and the app know attributes of their users that events do not show, such as the membership plan, the genres the user registered as favorites, and the balance of points. The marketer wants to target popups by such attributes. For example, the marketer shows a guide to the paid plan only to members on the free plan, and does not show it to members on the paid plan. Firebase Remote Config can also use the values of user properties that the app set as conditions for targeting ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). However, the delivery conditions of this product are currently only the target page or screen, the delivery period, behavior conditions, the first-use time, the language, and the app version. Behavior conditions count the events that users performed, so even if events show that a user joined the paid plan, they cannot show whether the user canceled it afterward. To target popups by attributes, an engineer needs to write the check in the website or the app, and in the app, release a version that includes the check. To solve this problem, the product adds the user properties that the website and the app set to the delivery conditions.

## Approach

The website and the app send the names and values of user properties to the delivery server through the SDK. The delivery server keeps the latest value of each user property for each user. The marketer adds conditions on user properties to the audience of a popup (Table 2, Table 3). The engineer's work ends with setting the user properties once, and the marketer can use the same user properties as conditions in popups registered afterward.

## New concepts

### User property

A user property is an attribute of a user that the website or the app expresses with a name and a value. For example, a user property whose name is plan and whose value is free means that the user is a member on the free plan. Google Analytics also defines user properties as attributes that describe segments of the user base, and the app sets their names and values ([Firebase](https://firebase.google.com/docs/analytics/web/user-properties)). When the website or the app sets a user property with the same name again, the value is replaced with the new value.

## Requirements

### Functional requirements

#### R1 The website and the app send the names and values of user properties to the delivery server.

The website and the app set user properties when they learn or change a user's attribute, for example, when a member logs in or changes the plan. The delivery server uses the received values in later checks of delivery conditions.

A value is a string, a number, or a time. A time serves to choose users by the days since something happened, such as "members who registered 14 days ago or more" and "users who canceled 30 days ago or more". Because the website and the app can set a time, they only need to set the time of the registration or the cancellation once, and do not have to calculate the number of days and set it again every day. The first-use time does not replace the time of registration. For members from before the product was embedded, the first-use time is the time when they first sent an event after the product was embedded.

#### R2 The delivery server accepts the registration of conditions on user properties in the audience.

A condition consists of the name of a user property and how to compare the value. The marketer chooses one of the comparisons in Table 1, according to the type of the value.

| Type of value | What the marketer registers | When a user meets the condition |
| --- | --- | --- |
| String | Either "is one of" or "is none of", and a list of values | For "is one of", the user's value exactly matches one of the values in the list. For "is none of", it matches none of them |
| Number | One of "at least", "at most", "greater than", and "less than", and a number | The user's value and the registered number meet the comparison |
| Time | Either "N days or more since" or "less than N days since", and the number of days N | The time from the user's value to the time of the check is N × 24 hours or more, or less than N × 24 hours |
| Any type | "Has no value" | The user has no value for the user property |

Firebase Remote Config can also compare user properties by an exact match with a list of values or by numeric magnitude ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). Firebase A/B Testing also offers "does not contain" as a condition on user properties ([Firebase](https://firebase.google.com/docs/ab-testing/abtest-inappmessaging)).

With "is none of", the marketer does not have to list every other plan to choose the users who are not on the paid plan. A list of values can also hold "no value". When the list holds only premium, members on other plans and users without a value, such as those who are not logged in, match. When the list holds premium and "no value", only members on other plans match. However, the delivery server cannot know attributes that were not set. Even a member on the paid plan is treated as a user with "no value" while not logged in.

A condition on a time counts 24 hours as one day, as do behavior conditions on the past N days. N is an integer of 1 or more. The delivery server keeps the values of user properties with no time limit (N1), so N has no upper limit.

The marketer can also put conditions on user properties next to other conditions, in the shared conditions or in an "or" group. For example, to show a popup to members on the paid plan and to users who added a product to the cart, the marketer puts "plan is one of the list (premium)" in the first group and "add\_to\_cart at least 1 time in this session" in the second group.

Table 2 shows an example of registering a popup that guides members on the free plan to the paid plan. The template fields are omitted.

| Setting | Value |
| --- | --- |
| Target page | Pages whose path starts with / (prefix match) |
| Delivery period | 2027-01-01 00:00 to 2027-01-31 23:59 |
| Shared conditions | plan is one of the list (free) |

Table 3 shows an example in which three users open a page during the delivery period of the popup in Table 2.

| User | Value of plan | Popup |
| --- | --- | --- |
| u-1001 | premium | Not shown |
| u-2002 | free | Shown |
| v-91be (not logged in) | None | Not shown |

### Non-functional requirements

#### N1 The delivery server keeps the latest values of user properties with no time limit.

The website and the app set user properties at moments that happen rarely, such as member registration and plan changes. The delivery server shows only events within 2 months of their occurrence in the list of events and the events of one user (PRD: Retaining and viewing events). However, user properties must be usable in delivery conditions even when their values were set more than 2 months ago.

## Out of scope

- Comparing the values of user properties by partial match or regular expressions
- Targeting popups by values set in the past

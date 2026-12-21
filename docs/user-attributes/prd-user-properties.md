# PRD: Delivery conditions on user properties

## Background

The website and the app know attributes of their users that events do not show, such as the membership plan, the genres the user registered as favorites, and the balance of points. The marketer wants to target popups by such attributes. For example, the marketer shows a guide to the paid plan only to members on the free plan, and does not show it to members on the paid plan. Firebase Remote Config can also use the values of user properties that the app set as conditions for targeting ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). However, the delivery conditions of this product are currently only the target page or screen, the delivery period, behavior conditions, the first-use time, the language, and the app version. Behavior conditions count the events that users performed, so even if events show that a user joined the paid plan, they cannot show whether the user canceled it afterward. To target popups by attributes, an engineer needs to write the check in the website or the app, and in the app, release a version that includes the check. To solve this problem, the product adds the user properties that the website and the app set to the delivery conditions.

## Approach

The website and the app send the names and values of user properties to the delivery server through the SDK. The delivery server keeps the latest value of each user property for each user. The marketer adds conditions on user properties to the delivery conditions of a popup (Table 1, Table 2). The engineer's work ends with setting the user properties once, and the marketer can use the same user properties as conditions in popups registered afterward.

## New concepts

### User property

A user property is an attribute of a user that the website or the app expresses with a name and a value. For example, a user property whose name is plan and whose value is free means that the user is a member on the free plan. Google Analytics also defines user properties as attributes that describe segments of the user base, and the app sets their names and values ([Firebase](https://firebase.google.com/docs/analytics/web/user-properties)). When the website or the app sets a user property with the same name again, the value is replaced with the new value.

## Requirements

### Functional requirements

#### R1 The website and the app send the names and values of user properties to the delivery server.

The website and the app set user properties when they learn or change a user's attribute, for example, when a member logs in or changes the plan. The delivery server uses the received values in later checks of delivery conditions. A value is a string or a number.

#### R2 The delivery server accepts, for each popup, the registration of conditions on user properties.

A condition consists of the name of a user property and how to compare the value. For a user property whose value is a string, the marketer registers a list of values, and the condition matches when the user's value exactly matches any of them. For a user property whose value is a number, the marketer registers one of at least, at most, greater than, and less than, and a number. Firebase Remote Config can also compare user properties by an exact match with a list of values or by numeric magnitude ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). When the marketer registers several conditions for one popup, users who match all conditions match the delivery conditions. When the user has no value for that user property, the condition does not match.

Table 1 shows an example of registering a popup that guides members on the free plan to the paid plan. The template fields are omitted.

| Setting | Value |
| --- | --- |
| Target page | Pages whose path starts with / (prefix match) |
| Delivery period | 2027-01-01 00:00 to 2027-01-31 23:59 |
| User property condition | plan matches free |

Table 2 shows an example in which three users open a page during the delivery period of the popup in Table 1.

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
- Importing user properties in bulk from the servers of the website or the app

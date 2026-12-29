# DD: Delivery conditions on user properties

## Background

PRD: Delivery conditions on user properties requires the website and the app to send the names and values of user properties to the delivery server (R1), and the delivery server to accept the registration of conditions on user properties in the audience (R2). A value is a string, a number, or a time. In addition, the delivery server keeps the latest values of user properties with no time limit (N1). The website and the app set user properties at moments that happen rarely, such as member registration and plan changes. On the other hand, the delivery server compares the user's values with the conditions each time it decides which popup to show.

The question this DD answers is where, and as the values of which user, the delivery server should keep the values of user properties that are set rarely, so that it can compare them with the conditions on every decision.

## Overview

The SDKs and the delivery server check the conditions on user properties in the following order.

1. The website and the app set the names and values of user properties with a function of the SDK.
2. The SDK sends the set name, value, and time of setting in a request without waiting for the sending interval of events.
3. When the delivery server records the events of the request, it stores the values of user properties in a table separate from the events (Q1). The delivery server links the values to the user's key. The key is the user ID if the latest period of the visitor ID has one, and the visitor ID otherwise (Q2).
4. When the delivery server decides which popup to show, it reads the values of the user's key and compares them with the rows in the audience of each popup.

In this design, the following two points involve a trade-off between alternatives and require a decision.

- Where to keep the values (Q1, R1, N1): The values survive even when the browser's storage is cleared. In exchange, the delivery server keeps a table of user properties.
- Which key to link the values to (Q2, R1): Values set on any device logged in with the same user ID can be used. In exchange, values set while not logged in are not carried over to the user after login.

## Q1 Where to keep the values

Under N1, the delivery server must be able to use values set more than 2 months ago in delivery conditions. In addition, under R1, the website and the app set a value when they learn or change it, so they do not always set the same value every time.

### Chosen design: The delivery server stores the values in a table of user properties

The delivery server keeps a table that holds the user's key, the name, the value, and the time of setting, separate from the events table. The primary key is the pair of the user's key and the name. When a request contains user properties, the delivery server adds a row for that name or rewrites the stored value. The delivery server does not delete the rows of this table by age, so a value that the website or the app set only once can be used after 2 months (N1). When the delivery server decides which popup to show, it reads the user's values through the primary key index.

Requests that contain user properties are sent only when the website or the app sets a value. Therefore, writes to the table happen only in processing that happens rarely.

### Rejected alternative: The SDK stores the values in the browser or on the device and sends them on every request

Another option is for the SDK to store the set values in the browser's localStorage or on the device, and, like the language and the app version, to send all values on every request. With this method, the delivery server does not store the values and can check with the values in the request.

However, Safari deletes the storage that scripts can write to when the user has not used the site for 7 days ([WebKit](https://webkit.org/blog/10218/full-third-party-cookie-blocking-and-more/)). On a website that set plan only once at member registration, the value of a user who did not visit for 8 days or more disappears, and the user no longer matches the condition afterward, which violates N1. Therefore, we choose the chosen design.

## Q2 Which key to link the values to

R1 requires values that represent attributes of the user. An attribute such as the plan is an attribute of the member, not of the browser or the device that the member uses. On the other hand, DD: Linking user IDs counts the events after a logout, or after a login with another user ID, as a different user from those before.

### Chosen design: Link to the user's key determined by the latest period of the visitor ID

As with the assignment key decided in DD: Control groups, the delivery server determines the user's key by the latest period of the visitor ID. The key is the user ID if the latest period has one, and the visitor ID otherwise. The delivery server stores the values under the key at the time it accepts the request, and reads the values of the same key at decision time.

With this method, plan set on the website as u-1001 can also be used in the app logged in with the same user ID. In addition, after u-1001 logs out on a computer shared with family, the key changes to the visitor ID, so the plan of u-1001 does not apply to the family.

In exchange, values set while not logged in are linked to the visitor ID, so they are not carried over to the user after login. This is the same treatment as the group assigned in DD: Control groups.

### Rejected alternative: Always link to the visitor ID

Another option is for the delivery server to link the values to the visitor ID regardless of the login state. With this method, values set before login can keep being used in that browser, and no process to determine the key is needed.

However, plan set on the website cannot be used in the app, and the app needs to set the same value separately. Furthermore, even after u-1001 logs out, the plan of u-1001 stays on the visitor ID of that computer, and popups for u-1001 are shown to the family. This contradicts DD: Linking user IDs counting the time after a logout as a different user, so we choose the chosen design.

## Detailed design

### SDK function

The SDKs of the website and the app provide a function that sets a user property. The function takes a name and a value that is a string, a number, or a time. It takes a time in the standard type of each language for times, such as Date in JavaScript. When null is passed as the value, the SDK sends a request to the delivery server to clear the value of that name. The SDK sends the set value in a request without waiting for the sending interval of events. The website SDK sends it at the end of the task that called the function, and the app SDKs send it once 0.5 seconds have passed since the previous request. When the same name is set again before sending, the SDK sends only the last value, because the delivery server overwrites an old value with a new one and the earlier value does not need to be sent. The app SDKs hold values set before the function that starts sending (start) until sending starts, as they do events. If they sent the values before that, the delivery server would store them as values of the visitor ID rather than of the logged-in user. When the request fails, the SDK keeps the values and resends them as it does events.

### Request format

```proto
message UserProperty {
  string name = 1;
  oneof value {
    string string_value = 2;
    double number_value = 3;
    int64 time_value_ms = 5;  // Time (Unix time in milliseconds)
  }  // When none is set, the value of that name is cleared
  int64 set_at_ms = 4;  // Time when the website or the app set the value
}

message CollectRequest {
  // Fields 1 to 6, from sent_at_ms to app_version, do not change
  repeated UserProperty user_properties = 7;
}
```

When the delivery server receives a value set before the stored value, it does not rewrite the table. This keeps a resent request from overwriting a value set later with an older value. The delivery server stores the user properties of the request before it decides which popup to show. Therefore, even on the page where the user changed the plan, the delivery server can check with the new value.

### Limits on names and values

A name is a string of up to 40 characters that starts with a letter and consists of letters, digits, and underscores. A string value is up to 100 characters. The delivery server accepts up to 25 kinds of names, and does not store values of new names beyond that. Google Analytics also allows up to 25 user properties per project ([Firebase](https://firebase.google.com/docs/analytics/web/user-properties)). User properties are a small number of attributes that the engineers of the website or the app decide. The limit keeps the table from growing by the number of names when names that differ per user are set by mistake.

### Check

For each request, the delivery server reads the values of the user's key once, and compares them with the rows on user properties in the audiences as follows, by the type of the value.

1. "Is one of" for strings is met when the value exactly matches one of the values in the list. The comparison is case-sensitive. If the list includes "no value", it is also met when the user has no value. "Is none of" is met when "is one of" with the same list is not met.
2. A numeric condition compares the value as a number, and is met when they meet the comparison.
3. A condition on a time compares the time from the value to the occurrence time of the triggering event with N × 24 hours. When the value is later than the occurrence time of the triggering event, neither "N days or more since" nor "less than N days since" is met, because the days since something that has not happened yet cannot be counted.
4. "Has no value" is met when the user has no value.

When the type of the value differs from the condition, the value matches none of the strings in a list and does not meet a condition on a number or a time. As with rows on the first-use time, the delivery server checks rows on user properties before behavior conditions.

### Registration page

In the input fields of the audience, the delivery server lets the marketer also choose a user property as the kind of a row. The marketer chooses one of the names accepted so far, and enters how to compare and the value. The comparison determines the type of the value to compare. To include "no value" in a list of values, the marketer checks the checkbox next to the list.

## Out of scope

- Carrying over user properties set while not logged in to the user after login

## References

- Firebase, "[Remote Config conditional expression reference](https://firebase.google.com/docs/remote-config/condition-reference)", Firebase Documentation
- Firebase, "[Set user properties](https://firebase.google.com/docs/analytics/web/user-properties)", Firebase Documentation
- WebKit, "[Full Third-Party Cookie Blocking and More](https://webkit.org/blog/10218/full-third-party-cookie-blocking-and-more/)"

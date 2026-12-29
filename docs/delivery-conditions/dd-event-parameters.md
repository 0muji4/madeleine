# DD: Behavior conditions on event parameter values

## Background

PRD: Behavior conditions on event parameter values requires the delivery server to accept, for each behavior condition, the registration of event parameter conditions (R1). A condition consists of the name of a parameter and a comparison that depends on the type of the value. Strings are compared by "is one of" or "is none of" a list of values, numbers by one of "at least", "at most", "greater than", and "less than", and booleans by match with true or false. For any type, a condition can also be "has no value", which means that the event has no such parameter. In addition, the delivery server counts, as the count of a behavior condition, only the events that meet all of its event parameter conditions (R2). The requirement set by PRD: In-session delivery conditions, that the website shows the popup within 1 second after the user meets the behavior conditions, also applies to these conditions.

For event name conditions, the delivery server uses the index that includes the event name to read the events with the event name in the condition from newest to oldest, and stops reading when the count reaches the count in the condition. When parameter conditions are added, the delivery server must count while skipping events that have the same event name but do not meet the parameter conditions. Therefore, the number of events that it reads before the count is reached is not bounded by the count. Furthermore, this index does not hold the parameter values, so the delivery server would read a page of the table for each event it reads to check the parameter values.

The question this DD answers is where the delivery server must read each event's parameter values from to keep the display within 1 second after the user meets the conditions.

## Overview

The delivery server evaluates behavior conditions with event parameter conditions in the following order.

1. The marketer registers event parameter conditions for each behavior condition. The delivery server stores the event parameter conditions together with the behavior condition.
2. The delivery server reads the events with the event name in the condition from newest to oldest, in the same range as event name conditions. The delivery server reads each event's parameter values from the index (Q1) and counts the events that meet all the event parameter conditions. The delivery server stops reading when the count reaches the count in the condition or when it has read 10,000 events.
3. The response and display after the evaluation, and the time at which the SDK sends events, are the same as in-session delivery conditions.

In this architecture, the following one point involves a trade-off between options and requires a decision.

- Where to read parameter values (Q1, R2): An evaluation reads only tens of pages; in exchange, the index that includes the event name grows by the size of the parameter values.

## Q1 Where to read parameter values

Under R2, the delivery server must check the parameter values of each event with the event name in the condition. The heaviest case is when the range holds many events with the same name and none of them meets the parameter conditions. In this case, the delivery server reads all events in the range without reaching the count. As in DD: Cross-session delivery conditions, a visitor who has 100 events a day for 30 days has 3,000 events. Even when all 3,000 events have the same name, the delivery server must finish the evaluation in a time well below 1 second.

### Chosen design: Include parameter values in the index that includes the event name

The delivery server replaces the index that includes the event name with one that also includes the parameter values. The order of the index (visitor ID, event name, occurrence time) stays the same, and each entry holds the parameter values through INCLUDE. Columns added with INCLUDE are not part of the search key, and are used to return their values in searches that read only the index ([PostgreSQL](https://www.postgresql.org/docs/current/indexes-index-only-scans.html)). Therefore, the delivery server can check the parameter values without reading the table while it walks the index entries from newest to oldest. The delivery server can count paths for page view conditions without reading the table for the same reason: this index includes the URL.

We loaded 1.5 million events, in order of occurrence time, into a table with the same columns and indexes as events, and measured the evaluation query for a visitor who sent 3,000 add\_to\_cart events in the past 30 days, none of which meets the parameter conditions. PostgreSQL read 48 pages, and the query finished in 1.1 ms.

With this method, the index grows by the size of the parameter values. When the parameter values average 48 bytes, the index for 1.5 million events grows from 86 MB to 164 MB, an increase of about 52 bytes per event. This index replaces the current index, so the number of indexes updated at each recording stays the same, and the amount written grows by the parameter values. The pages of the index read for page view conditions also grow by the same ratio.

### Rejected alternative: Keep the current index and read parameter values from the table

Another possible method is to leave the index as it is and have the delivery server read the parameter values from a page of the table for each event it reads. With this method, both the size of the index and the recording process stay as they are.

However, the events of one visitor are written mixed with the events of other visitors over 30 days, so they are spread over many pages of the table. In the same measurement, PostgreSQL read 2,859 pages to read the 3,000 events, and the query took 6.9 ms even when the pages were in memory. When the pages are not in memory, the delivery server reads from the disk 2,859 times. For example, Amazon EBS gp3 has a baseline performance of 3,000 reads and writes per second and single-digit millisecond latency ([AWS](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html)). On this disk, one evaluation alone uses about 1 second of the baseline performance, and if one read takes 1 ms, the reads alone take about 2.9 seconds. The pages of events from 30 days ago are not necessarily still in memory, so this method cannot keep the display within 1 second.

### Rejected alternative: Create an expression index for each chosen parameter name

Another possible method is for the delivery server to create, for each parameter name, an expression index ordered by visitor ID, event name, the value of that parameter, and occurrence time. For string conditions, the delivery server can read only the events that match the values in the condition, so it can stop reading when the count reaches the count in the condition. It reads fewer pages than the chosen design. If engineers narrow the parameters used in conditions to a few in advance, the indexes updated at each recording increase by only a few, and the recording load is not much different from the chosen design. The chosen design also increases the amount written by the parameter values.

However, with this method, the marketer can use only the parameters that have an index in conditions. Each time the marketer wants to use a new parameter in a condition, an engineer must create an index on all the monthly tables kept in PostgreSQL, and the condition cannot be evaluated until the index is created. The background of PRD: Behavior conditions on event parameter values names as the problem that the marketer cannot try guidance because each idea requires an engineer's work. This method only replaces that work, from adding event names to creating indexes. With the chosen design, once engineers attach parameters to events, the marketer can create conditions on any parameter without waiting for anyone's work. Therefore, we choose the chosen design.

### Rejected alternative: Create a GIN index on parameter values

A GIN index in PostgreSQL is an index for searching inside jsonb values. The jsonb\_path\_ops operator class supports the containment operator @> and the jsonpath operators @? and @@ ([PostgreSQL](https://www.postgresql.org/docs/current/datatype-json.html)). However, a GIN index searches using only the == comparisons that it extracts from the jsonpath. Therefore, for a number condition such as "price is at least 10000" (R1), the delivery server cannot narrow the events with the index and would read the parameter values from the table.

## Detailed design

### Storing event parameter conditions

The delivery server stores event parameter conditions in rows separate from behavior conditions, and each row holds the behavior condition it belongs to. A row consists of the parameter name, the comparison, and the value. A string condition holds a list of values and whether the list includes "no value", a number condition holds a number, and a boolean condition holds true or false. A condition whose comparison is "has no value" holds no value. Behavior conditions without rows of event parameter conditions are evaluated as before. The delivery server does not accept event parameter conditions on page view conditions.

### Evaluation

The delivery server compares each event's parameter value by the type of the condition as follows.

1. "Is one of" for strings is met when the value is a JSON string that matches one of the values in the list. If the list includes "no value", it is also met when the event has no parameter with that name. "Is none of" is met when "is one of" with the same list is not met.
2. A number condition is met when the value is a JSON number that meets the comparison with the registered number. The delivery server records values that the SDK sent as integers and as decimals as the same JSON numbers, so it can compare them without distinguishing them.
3. A boolean condition is met when the value is a JSON boolean that matches the registered value.
4. "Has no value" is met when the event has no parameter with that name.

When the type of the value differs from the condition, the value matches none of the strings in a list and does not meet a number or boolean condition.

For behavior conditions with event parameter conditions, the delivery server reads up to 10,000 events from newest to oldest. 10,000 is the same limit as for page view conditions, and corresponds to about 330 a day over 30 days. The delivery server does not count events older than this limit.

### VACUUM for checking values with the index alone

Even in searches that read only the index, PostgreSQL uses the visibility map to decide whether a row is visible, and reads the table when the bit for the page is not set. The bit is not set on the pages of rows written recently ([PostgreSQL](https://www.postgresql.org/docs/current/indexes-index-only-scans.html)). VACUUM sets the bit ([PostgreSQL](https://www.postgresql.org/docs/current/routine-vacuuming.html)). For a table that only receives inserts, autovacuum by default runs when the rows inserted since the last vacuum exceed 20% of the unfrozen pages plus 1,000 rows ([PostgreSQL](https://www.postgresql.org/docs/current/runtime-config-vacuum.html)). A monthly table holds hundreds of millions of rows at the end of the month, so with the defaults, the pages of several days of events have no bit set.

Therefore, when the delivery server creates a monthly table, it sets the insert scale factor of autovacuum to 0 and the row threshold to 1 million rows. Even at the peak of about 1,000 events per second, 1 million rows correspond to about 17 minutes of recording. Therefore, the pages without the bit set are limited to the pages of the latest recordings. This setting works in the same way for reading page view conditions.

### When to send events

The delivery server also includes, as before, the event names of behavior conditions with event parameter conditions in condition\_event\_names of the response. The SDK does not know the parameter conditions, so it sends events with those event names without batching, regardless of their parameter values.

### Operator pages

The delivery server adds to the form a table of event parameter conditions, in which each row chooses the behavior condition row it belongs to. The marketer enters the parameter name, chooses a comparison, and enters, according to the comparison, a list of values, a number, or true or false. To include "no value" in a list of values, the marketer checks the checkbox next to the list. The comparison determines the type of the value: "Is one of" and "Is none of" compare strings, "Is true or false" compares booleans, "Has no value" checks that the parameter is absent, and the others compare numbers. The sentence of the audience shows a condition as a phrase such as "add\_to\_cart (category is sneakers, price is at least 10000) at least 1 time in the past 7 days".

## References

- PostgreSQL, "[Index-Only Scans and Covering Indexes](https://www.postgresql.org/docs/current/indexes-index-only-scans.html)", PostgreSQL Documentation
- PostgreSQL, "[JSON Types](https://www.postgresql.org/docs/current/datatype-json.html)", PostgreSQL Documentation
- PostgreSQL, "[Routine Vacuuming](https://www.postgresql.org/docs/current/routine-vacuuming.html)", PostgreSQL Documentation
- PostgreSQL, "[Vacuuming](https://www.postgresql.org/docs/current/runtime-config-vacuum.html)", PostgreSQL Documentation
- AWS, "[Amazon EBS General Purpose SSD volumes](https://docs.aws.amazon.com/ebs/latest/userguide/general-purpose.html)", Amazon EBS User Guide

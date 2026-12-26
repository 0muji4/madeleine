# DD: Comparing effectiveness

## Background

PRD: Comparing effectiveness requires the delivery server to accept, for each popup, the registration of the conversion event and the conversion window (R1). The website and the app send, as an event, the fact that a user in the control group matched the delivery conditions (R2). The delivery server computes the conversion rates of the shown group and the control group from all events since the start of the delivery period and shows them (R3). It also shows the results of a popup whose delivery period and conversion window add up to 90 days in about 10 seconds, and within 1 minute at most (N1), without a new server or paid service (N2).

The event of R2 is popup_holdout, decided in DD: Control groups. popup_holdout and popup_impression are both sent at the time the popup would be shown, so the delivery server can count the users who sent these events, by the same criterion, as the users of each group who matched the delivery conditions.

Conversion events such as purchases arrive often, as a part of the events that the delivery server records. The marketer, by contrast, checks the conversion rates only when opening the results page. Also, events more than 2 months old are dropped from PostgreSQL with their monthly table, and remain only in the files in object storage (DD: Retaining and viewing events). The question this DD answers is how the delivery server computes conversion rates, including the events dropped from PostgreSQL, without making the recording of events heavier.

## Overview

The delivery server shows conversion rates in this order:

1. The marketer enters, on the popup registration page, the conversion event name and the conversion window, as a number of days from 1 to 30.
2. When the marketer opens the results page of the popup, the delivery server loads, of the events of the months dropped from PostgreSQL, only those that the results of that popup use, from the files in object storage into a temporary table of PostgreSQL (Q2).
3. The delivery server reads the popup_impression and popup_holdout of that popup from the events table and the temporary table, and counts users per group (Q1).
4. For each user, the delivery server checks whether the conversion event occurred within the conversion window after that event, and computes the conversion rate of each group.

In the example of Table 1 of the PRD, the conversion rate of the shown group is 12.0% (480 of 4,000 users), and that of the control group is 10.0% (100 of 1,000 users). The delivery server shows the two conversion rates and their difference of +2.0 points.

Of this design, two decisions have trade-offs between options:

- When to aggregate (Q1, R3): in exchange for reading more each time the results page opens, in proportion to the number of users who matched the delivery conditions, the delivery server adds no load to recording events.
- How to read the events dropped from PostgreSQL (Q2, R3, N1, N2): in exchange for sorting the rows when it exports them, the delivery server reads only the parts of the files that the results use.

## Q1 When to aggregate

A conversion event is an event that the marketer chooses, such as a purchase, and is often an event that the delivery server records frequently.

### Chosen design: Compute from the recorded events each time the results page opens

When the marketer opens the results page, the delivery server reads the popup_impression and popup_holdout of that popup and lists the users per group. For each user, the delivery server looks for one conversion event between the occurrence time of that event and the registered number of days after it, using the existing index per event name. The number of users for whom it finds one is the number of users who converted.

In this design, the recording of events stays as it is, with no processing added for conversion rates.

In exchange, each time the page opens, the delivery server looks up the index as many times as the number of users who matched the delivery conditions. The time to open the page grows in proportion to this number of users. When each user has about 11 events, the delivery server computes the results for the 5,000 users of Table 1 of the PRD in 36 ms, and for 10 times as many, 50,000 users, in 420 ms.

### Rejected alternative: Count the users per group each time a conversion event is recorded

The delivery server could, each time it records a conversion event, look for the popups whose delivery conditions the user matched within the conversion window, and add one to the number of users who converted in the group. In this design, the results page only reads the counted numbers, so it opens fast however many users there are.

However, in this design, the delivery server needs to look for the user's popup_impression and popup_holdout each time it records an event used as a conversion event. The results page opens as often as the marketer checks whether to continue or stop, far less often than conversion events arrive. Adding reads to recording events, which happens frequently, to make opening the page, which happens rarely, lighter puts the load in the wrong place.

Therefore, this DD adopts the chosen design, which adds no load to recording events.

## Q2 How to read the events dropped from PostgreSQL

PostgreSQL holds the events of this month and of the two or three months before it. For a popup whose delivery started earlier, the delivery server also needs to read events from the Parquet files that it exported to object storage (R3). The file of one day has about 30 million events, so 90 days have about 2.7 billion. Of these, the results use only the popup_impression and popup_holdout of that popup and the conversion events of the users who caused them.

### Chosen design: Load only the events that the results use from the files into a temporary table of PostgreSQL

When the delivery server exports the events of one day to a file, it sorts the rows by event name. A Parquet file splits its rows into groups of a fixed number of rows (row groups), and has the minimum and maximum of each column for each row group. When the rows are in the order of event names, the delivery server can tell from the minimum and maximum of the event name which row groups to read. It also reads only the columns of the visitor ID, the event name, the event parameters and the occurrence time. In a test with 30 million rows of synthetic data, the amount to read for one day fell from about 1.1 GB, in a file sorted by occurrence time, to about 20 MB in a file sorted by event name.

The delivery server puts the events that it read into a temporary table of PostgreSQL. It then counts with the same SQL as the chosen design of Q1, over the events table and the temporary table together. The periods of user IDs are in PostgreSQL, so the delivery server groups users in the same way wherever their events are.

In a prototype, loading the about 440,000 popup_impression and popup_holdout of one popup and about 270,000 conversion events from the about 2.7 billion events of 90 days, and counting them, took about 9 seconds on a local environment. This does not include the transfer from object storage. The implementation took about 14 seconds for a popup with about 400,000 users over 90 days, with a simulated delay of 30 milliseconds for each request to object storage. It used 2 CPU cores to decode the files, and about 250 MB of memory.

This design works with only the existing delivery server, PostgreSQL and object storage, so it meets N2.

In exchange, the sort at export takes time and temporary disk space of PostgreSQL. Sorting 3 million rows lengthened reading them from 0.7 to 1.4 seconds and created about 380 MB of temporary files. For the about 30 million rows of one day, the temporary files are expected to take about 4 GB. The sort happens only once per daily file. Also, the more often users cause the conversion event, the more the delivery server reads. An event such as page_view, which most users cause on every visit, is expected to take longer than the 1 minute of N1. However, an event that most users cause even without seeing the popup is of no use as a conversion event for comparing the effect.

### Rejected alternative: Compute and store the results before dropping the events

Before it drops a monthly table, the delivery server could compute the results that use its events and store them in PostgreSQL. In this design, the results page only reads the stored values, so it opens fast. The delivery server also needs no process that reads the exported files.

However, this design can later show only the values that were decided before the events were dropped. If only the conversion rates are stored, the delivery server cannot compute their daily trend from the stored values when it is needed later. Each new value to show also adds a process that stores it and a place to store it. The events remain in the files, so the delivery server can compute a value from the events when it is needed.

### Rejected alternative: Aggregate the files with a query engine

A query engine could aggregate the Parquet files directly. DuckDB can be embedded in the delivery server, so it needs no new server ([DuckDB](https://github.com/duckdb/duckdb-go)). It loaded the same events of 90 days as the prototype of the chosen design in about 6 seconds. Amazon Athena would use neither the CPU nor the memory of the delivery server.

However, with DuckDB embedded, building the delivery server requires a C compiler, and reading S3-compatible object storage requires a separate extension (httpfs). The prototype of the chosen design read the files in about 7 seconds, so the difference is only about 1 second. Athena is a paid service, and organizations that use object storage other than that of AWS cannot use it.

Therefore, this DD adopts the chosen design, which meets N1 and N2 with only the existing components.

## Detailed design

### Registering conversion events

The delivery server adds input fields for the conversion event name and the number of days of the conversion window to the popup registration and edit pages. The conversion event is optional, and the results page of a popup without a conversion event shows only the number of users in each group. The results page of a popup whose control group ratio is 0% shows only the conversion rate of the shown group.

### Users counted

The delivery server groups popup_impression and popup_holdout per user by the periods decided in DD: Linking user IDs. If the period at the time of the event has a user ID, the delivery server counts the event as that user ID's user. Otherwise, it counts the event as the user of that visitor ID's period. If the same user has several popup_impression or popup_holdout events, the delivery server starts counting conversions from the earliest. The delivery server also looks for conversion events in all periods of the same user.

The delivery server also counts users whose conversion window has not passed yet. The conversion rate of these users can rise after the window passes. However, users are split into the two groups at random, so the share of users whose window has not passed is the same in both groups, and the difference is not biased.

### Months read from the files

The delivery server reads a month from its monthly table if the table is still in PostgreSQL, and reads only the dropped months from the files. A delivery server without object storage does not drop monthly tables, so it reads all events from PostgreSQL.

The delivery server reads the files in two passes. In the first, it reads the popup_impression and popup_holdout of the popup, and finds the visitor IDs of the users who caused them. In the second, it reads the conversion events of those visitor IDs. It loads only one conversion event for each conversion window of a visitor ID, because one is enough to tell that the user converted.

The organization can delete old files, or move them to a storage class that takes time to read. When the delivery server cannot read a file that the results use, it does not show values computed from the remaining events. Instead, it shows that it cannot compute the results and the dates that it could not read.

To leave the recording of events undisturbed, the delivery server computes results from the files for only one request at a time, and uses at most 2 CPU cores to decode them.

### Results page

The delivery server adds a results page per popup to the operator pages and links it from the popup list. The results page shows, in the same form as Table 1 of the PRD, the users of each group who matched the delivery conditions, the users who converted and the conversion rate, followed by the difference in conversion rates. The delivery server adds to the events table an index for reading popup_impression and popup_holdout by popup ID.

## Out of scope

- Showing the daily trend of the conversion rates

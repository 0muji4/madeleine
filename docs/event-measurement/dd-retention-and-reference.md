# DD: Retaining and viewing events

## Background

PRD: Retaining and viewing events requires the delivery server to show a list of the visitor IDs of the users who generated events in a specified period (R1), and to show the events of the user with a specified visitor ID in order of occurrence (R2). It also requires the delivery server to retain recorded events with no time limit (N1), and to show the list for a one-week period within 10 seconds (N2).

The records grow by about 3.3 TB a year and remain with no time limit. As the records grow, the amount the delivery server reads to build a list grows, and so do the indexes it updates each time it writes an event. The question this DD answers is how to split and store the records, and what to use to search them, so that the delivery server can show the list and a user's events quickly even as the records keep growing.

## Overview

The delivery server stores and searches records as follows (Figure 1).

1. The delivery server stores records split into tables by the month of the occurrence time, and creates the next month's table in advance (Q1).
2. The delivery server puts an index ordered by visitor ID, occurrence time, and reception time on each monthly table.
3. For R1, the delivery server reads the indexes of the monthly tables that contain the period in visitor ID order, and shows the list of visitor IDs in pages of 100 entries (Q2).
4. For R2, the delivery server searches the same indexes for the records of the specified visitor ID, and shows them in order of occurrence time.
5. For now, an engineer uses port forwarding to forward a page that is exposed only on the loopback address to their own machine, and opens it there.

![Figure 1: Storing and searching records](images/dd-retention-and-reference-1.svg)

Figure 1: Storing and searching records. The text in parentheses shows the design questions and requirements that determine each operation.

In this design, the following two points involve a trade-off between alternatives and require a decision.

- How to split the records (Q1, N2): The number of indexes that R2 searches grows with the number of months. In exchange, the amount read to build a list and the indexes that writes update stay within one month's worth, regardless of the amount of records.
- How to build the list of visitor IDs (Q2, R1, N2): Building one page of the list takes tens of milliseconds. In exchange, the process that records events stays light.

## Q1 How to split the records

The records grow by about 3.3 TB a year and remain with no time limit (N1). N2 requires the delivery server to show the list for a one-week period within 10 seconds, however much the records grow. In addition, writing records must keep handling about 1,000 events per second at peak as the records grow (N1 of PRD: Recording events).

### Chosen design: Split by the month of the occurrence time

The delivery server stores records split into tables by the month of the occurrence time (partitioning). PostgreSQL routes each row it writes to the table for the month of that row's occurrence time. When reading, PostgreSQL reads only the monthly tables that contain the range of occurrence times in the condition ([PostgreSQL](https://www.postgresql.org/docs/current/ddl-partitioning.html)). Each monthly table also has its own index.

Therefore, to build the list in R1, the delivery server reads only the monthly tables that contain the period, and the amount it reads stays constant no matter how many years of records accumulate. In addition, when the delivery server writes an event, it updates only the index of this month's table. One month of records is about 270 GB (9 GB × 30 days). The delivery server splits by occurrence time because R1 specifies the period by occurrence time.

The monthly table that a record is written to must exist before the write. The corrected occurrence time of an event from a genuine SDK falls between 11 minutes before the reception time and the reception time (DD: Recording events). Therefore, the write target is this month's table, or, just after the month changes, the previous month's table. The delivery server checks whether this month's and next month's tables exist when it starts and once a day after that, and creates them if they do not exist. If the delivery server tries to write while a table is missing, the write fails and the browser resends the event, so the event is recorded after the table is created.

With this method, for R2 the delivery server searches the indexes of all monthly tables for the records of the specified visitor ID. The monthly tables increase by 12 a year, so with 10 years of records, the delivery server searches 120 indexes for each R2 request. However, the delivery server reads only one user's records in each index, so the amount R2 reads is limited to the amount of that user's records. In addition, when the organization decides to delete the records of an old period, the delivery server can drop that month's table as a whole.

### Rejected alternative: Keep storing records in a single table

Another option is to keep storing records in a single table. With this method, R2 searches only one index, and no process to create monthly tables is needed. Even if disk space runs short, the capacity can be increased later, so the delivery server can keep running with a single table.

However, to build the list in R1, the delivery server reads the index ordered by visitor ID and looks for the events in the period among each user's events from the entire history. The amount read grows with the records. With 10 years of records, it is up to about 120 times the amount read when the records are split by month. This contradicts meeting N2 regardless of the amount of records. In addition, each time the delivery server writes a record, it updates an arbitrary position in an index that contains the records of the entire history. Once the index no longer fits in memory, every write causes a disk read. Therefore, we choose to split by the month of the occurrence time.

## Q2 How to build the list of visitor IDs

To build the list in R1, the delivery server needs to collect the visitor IDs that generated events in the period, without duplicates. N2 requires the delivery server to show the list for a one-week period within 10 seconds.

### Chosen design: Build the list from the index in visitor ID order

For R1, the delivery server reads the events that occurred in the specified period from the index ordered by visitor ID and occurrence time, which it already has for R2, and builds the list of visitor IDs without duplicates. A one-week period contains about 7 million visitor IDs, and a person cannot choose from them by eye even if the delivery server shows them all at once. Therefore, the delivery server splits the list into pages of 100 entries in visitor ID order.

The delivery server reads the indexes of the monthly tables that contain the period in visitor ID order, skips events outside the period, and stops reading once it has 100 users. Therefore, for one page, the delivery server reads that month's events for about 100 users. In a test with data in which each user appears on 5 days a month and generates 30 events a day, the delivery server built one page of the list for a one-week period on a local environment in 42 milliseconds for the first page and 52 milliseconds for a page in the middle.

With this method, the process that records events stays as it is.

### Rejected alternative: Build a table of visitor IDs per day when recording

Another option is to add the pair of the event's occurrence date and visitor ID to a table of visitor IDs per day, in the transaction that records the event. With this table, the delivery server reads for one page only as many rows as the number of days on which about 100 users appeared in the period. In a test with about 10.2 million rows for one week, the delivery server built one page in about 1 millisecond on a local environment. However, with this method, each time the delivery server records an event, it performs one more insert into this table. The delivery server records about 30 million events a day, so the inserts also increase by about 30 million a day. About 29/30 of them duplicate an existing pair and are skipped, but each one still searches the index of the unique constraint.

Both methods meet the 10 seconds of N2. Therefore, we settle the trade-off by how often each process occurs. The process that records events occurs about 1,000 times per second at peak. In contrast, the process that shows the list occurs only when an engineer chooses a user. To keep the frequent recording process light, we choose to build the list from the index in visitor ID order.

## Detailed design

### Order in which events are shown

For R2, the delivery server shows the records of the specified visitor ID in order of occurrence time, and shows records with the same occurrence time in order of reception time. Because of resends, the order in which records are recorded can differ from the order in which they occurred. The following table shows an example in which the user's third event, add\_to\_cart, failed to send once and was resent. This event is recorded after the fourth event, page\_view, but R2 shows it in order of occurrence time.

| Recorded order | Occurrence time | Event name | Reception time | Shown order |
| --- | --- | --- | --- | --- |
| 1 | 10:00:00 | page\_view | 10:00:01 | 1 |
| 2 | 10:00:42 | page\_view | 10:00:43 | 2 |
| 3 | 10:03:50 | page\_view | 10:03:51 | 4 |
| 4 | 10:01:15 | add\_to\_cart | 10:04:30 | 3 |

### Period and time zone

The period in R1 is specified as dates in the time zone configured on the delivery server. The boundaries of the monthly tables are the start of each month in UTC. This keeps the table boundaries the same even if the time zone setting changes.

### DEFAULT partition

The delivery server creates only monthly tables, and lets the write of a row that fits no monthly table fail. If a table that receives such rows (a DEFAULT partition) exists, PostgreSQL checks, when a new monthly table is created, that the DEFAULT partition contains no rows for that month ([PostgreSQL](https://www.postgresql.org/docs/current/sql-createtable.html)). If the DEFAULT partition contains rows for that month, the monthly table for that month cannot be created.

### Viewing pages

For now, engineers are the ones who view the records. A screen that the marketer can open directly is handled in a later feature.

The delivery server exposes the pages for R1 and R2 only on the loopback address (127.0.0.1), on a port separate from the port that receives events. An engineer uses port forwarding over SSH or AWS Systems Manager to forward this port to their own machine and opens the pages there. The pages have no authentication, so only people who can log in to the server can open them.

In addition, the delivery server accepts only requests whose Host header has a loopback address as the host name. This prevents another website that the engineer opens on their own machine from reading the forwarded page through DNS rebinding.

## References

- PostgreSQL, "[Table Partitioning](https://www.postgresql.org/docs/current/ddl-partitioning.html)", PostgreSQL Documentation
- PostgreSQL, "[CREATE TABLE](https://www.postgresql.org/docs/current/sql-createtable.html)", PostgreSQL Documentation

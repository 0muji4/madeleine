# DD: Retaining and viewing events

## Background

PRD: Retaining and viewing events requires the delivery server to show a list of the visitor IDs of the users who generated events in a specified period (R1), and to show the events of the user with a specified visitor ID from the newest (R2). It also requires the delivery server to retain recorded events with no time limit (N1), to show events within 2 months of their occurrence in R1 and R2 (N2), and to show the list for a one-week period within 10 seconds (N3).

The records grow by about 10.7 GB a day and about 3.9 TB a year, and remain with no time limit. In contrast, R1 and R2 read only the records within 2 months of their occurrence. The question this DD answers is where and how to split and store the records, so that the delivery server keeps the records shown in R1 and R2 fast to read while it holds down the cost of storing the records that keep growing.

## Overview

The delivery server stores and searches records as follows (Figure 1).

1. The delivery server stores records in PostgreSQL, split into tables by the month of the occurrence time, and creates the next month's table in advance (Q1).
2. The delivery server puts an index ordered by visitor ID, occurrence time, and reception time on each monthly table.
3. When 4 days have passed since a month ended, the delivery server exports the records of that month's table as Parquet files to object storage (Q2, Q3).
4. The delivery server drops, as a whole, each monthly table that it has exported and whose records are all more than 2 months old.
5. For R1, the delivery server reads the indexes of the monthly tables that contain the period in visitor ID order, and shows the list of visitor IDs in pages of 100 entries (Q4).
6. For R2, the delivery server searches the same indexes for the records of the specified visitor ID within 2 months of their occurrence, and shows them in descending order of occurrence time.
7. For now, an engineer uses port forwarding to forward a page that is exposed only on the loopback address to their own machine, and opens it there.

![Figure 1: Storing and searching records](images/dd-retention-and-reference-1.svg)

Figure 1: Storing and searching records. The horizontal bars show which monthly tables each operation handles. PostgreSQL keeps this month's table and the tables for the two or three months before it. The text in parentheses shows the design questions that determine each operation.

In this design, the following four points involve a trade-off between alternatives and require a decision.

- How to split the records (Q1, N2): The number of indexes that R2 searches grows with the number of months. In exchange, the delivery server can drop old records month by month as a whole, and the amount read to build a list stays within one month's worth.
- Where to keep records older than 2 months (Q2, N1): The delivery server takes on the export. In exchange, the cost of storage falls to about one fifth of the database disk.
- When to export (Q3, N1): Records appear in object storage up to about one month and 4 days later. In exchange, the export runs once a month, and the delivery server can export a table to which no more rows are added as it is.
- How to build the list of visitor IDs (Q4, R1, N3): Building one page of the list takes tens of milliseconds. In exchange, the process that records events stays light.

## Q1 How to split the records

Under N2, R1 and R2 read the records within 2 months of their occurrence. Under N1, the delivery server must also retain older records, but it does not need to keep them where R1 and R2 can read them fast. Therefore, the delivery server removes records older than 2 months from the place that R1 and R2 read. The amount removed is about 900 million records, or about 320 GB (10.7 GB × 30 days), a month. In addition, writing records must keep handling about 1,000 events per second at peak while the removal runs (N1 of PRD: Recording events).

### Chosen design: Split by the month of the occurrence time

The delivery server stores records split into tables by the month of the occurrence time (partitioning). PostgreSQL routes each row it writes to the table for the month of that row's occurrence time. When reading, PostgreSQL reads only the monthly tables that contain the range of occurrence times in the condition ([PostgreSQL](https://www.postgresql.org/docs/current/ddl-partitioning.html)). Each monthly table also has its own index.

Therefore, the delivery server can remove a month's records older than 2 months just by detaching and dropping that month's table. The delivery server does not delete rows one by one, so removing about 900 million records writes no per-row WAL and causes no process that reclaims the space of deleted rows (VACUUM). In addition, to build the list in R1, the delivery server reads only the monthly tables that contain the period, and when it writes an event, it updates only the index of this month's table. The delivery server splits by occurrence time because both the period in R1 and the 2 months in N2 are determined by occurrence time.

The monthly table that a record is written to must exist before the write. The corrected occurrence time of an event from the website's SDK falls between 11 minutes before the reception time and the reception time (DD: Recording events). The app's SDK sends the events that occurred while the app was offline later, so their occurrence time falls between about 72 hours before the reception time and the reception time (PRD: Measuring app events). Therefore, the write target is this month's table, or, for about 3 days after the month changes, the previous month's table. The delivery server checks whether this month's and next month's tables exist when it starts and once a day after that, and creates them if they do not exist. If the delivery server tries to write while a table is missing, the write fails and the browser resends the event, so the event is recorded after the table is created.

With this method, for R2 the delivery server searches the indexes of the three or four monthly tables that remain in PostgreSQL for the records of the specified visitor ID. The delivery server reads only one user's records in each index, so the amount R2 reads is limited to that user's records for 2 months.

### Rejected alternative: Store records in a single table and delete old rows

Another option is to store records in a single table and periodically delete the rows older than 2 months. With this method, R2 searches only one index, and no process to create monthly tables is needed.

However, the delivery server would delete about 900 million rows one by one each month. PostgreSQL writes WAL for each deleted row, and the space of deleted rows remains until VACUUM reclaims it. Deleting about 1.07 million records, one month's worth, from 2 million records for 2 months with DELETE writes 176 MB of WAL for the DELETE and 49 MB for the VACUUM that follows, which is about 210 bytes per row. In contrast, dropping the same month as a monthly table writes 47 kB of WAL. Applying about 210 bytes per row to about 900 million rows a month, the deletion alone writes about 190 GB of WAL. This is about 60% of the about 320 GB (10.7 GB a day × 30 days) recorded in a month. In addition, VACUUM scans the whole of each index of the table every time it runs, so its load grows with the size of the whole table, which holds about 1.8 billion rows for 2 months, rather than with the number of rows deleted. This deletion and reclamation runs on the same table and indexes, and uses the same disk, as the writes of about 1,000 events per second. Therefore, we choose to split by the month of the occurrence time.

## Q2 Where to keep records older than 2 months

Under N1, the delivery server must keep retaining the records that it removes from PostgreSQL in Q1. The retained records keep growing by about 3.9 TB a year. R1 and R2 do not read the removed records.

### Chosen design: Export to object storage

The delivery server writes the records of a monthly table as Parquet files to S3-compatible object storage that the organization provides. The delivery server drops that month's table only after it confirms that the export has completed. When no object storage is configured, the delivery server does not drop monthly tables. Therefore, no records are lost in either case (N1).

Object storage costs less per unit stored than the database disk. For example, in the AWS Tokyo region, RDS gp3 storage costs 0.138 USD per GB-month, while S3 Standard costs 0.025 USD per GB-month, about 1/5.5 ([ISSOH](https://www.issoh.co.jp/column/details/16916/), [ISSOH](https://www.issoh.co.jp/tech/details/15443/)). Storing one year of records, about 3.9 TB, costs about 540 USD a month on gp3 and about 98 USD a month on S3 Standard. If the organization moves rarely read records to a storage class such as S3 Glacier Deep Archive, the unit price falls to 0.002 USD per GB-month.

Parquet is a format that stores values grouped by column ([Apache Parquet](https://parquet.apache.org/docs/)). Query engines such as Amazon Athena, BigQuery, DuckDB, and Apache Spark read Parquet files directly, so the organization can read the exported records in its own data platform.

### Rejected alternative: Keep storing all records in PostgreSQL

Another option is to keep storing all records in the monthly tables in PostgreSQL. With this method, the delivery server does not need to take on the export, and the records stay in one place. Because of Q1, the amount that R1 and R2 read does not change as the records grow.

However, the database disk grows by about 3.9 TB a year, and the cost of storage is about 5.5 times that of keeping the same records in object storage. The added disk also becomes a target of database backups. The delivery server would keep using a fast disk for records that R1 and R2 do not read, so we choose to export to object storage.

## Q3 When to export

Under Q2, the delivery server exports records from PostgreSQL to object storage. The export must write each record exactly once, with nothing missed and nothing duplicated. A record missed by the export is a lost record, which violates N1.

### Chosen design: Export a month's table after the month ends

The delivery server exports the previous month's table after 4 days have passed since the month changed. Of the events that occurred in the previous month, the last to arrive are those that occurred while the app was offline and that the app sends just before the limit of 72 hours after their occurrence. Therefore, once about 3 days have passed since the month changed, no rows are added to the previous month's table. The remaining day or so is a margin for the delay between receiving an event and committing its write. Because the delivery server exports a table to which no more rows are added, it exports with nothing missed and nothing duplicated by writing all rows of that table.

The delivery server drops a monthly table after all records in it are more than 2 months old, that is, 2 months after the month ends. There are about 2 months between the export and the drop, so even if the export fails, the delivery server can export again in that time.

With this method, records appear in object storage 4 days after the month in which they occurred ends, up to about one month and 4 days late. N1 requires the delivery server to retain records without losing them, and does not require that the exported records be readable soon.

### Rejected alternative: Export every hour, split by reception time

Another option is to export every hour the records received in that hour. With this method, records appear in object storage in about an hour, and the organization can read even recent records in its own data platform.

However, with this method, to avoid missing rows whose writes commit across the hour boundary, the delivery server needs a mechanism that confirms, at each boundary, that the writes of all rows received before it have committed. In addition, to search records by a range of reception times, the delivery server would add an index on the reception time to each monthly table. N1 does not require that the exported records be readable soon, so we choose to export after the month ends, which lets the delivery server export a table to which no more rows are added as it is.

## Q4 How to build the list of visitor IDs

To build the list in R1, the delivery server needs to collect the visitor IDs that generated events in the period, without duplicates. N3 requires the delivery server to show the list for a one-week period within 10 seconds.

### Chosen design: Build the list from the index in visitor ID order

For R1, the delivery server reads the events that occurred in the specified period from the index ordered by visitor ID and occurrence time, which it already has for R2, and builds the list of visitor IDs without duplicates. A one-week period contains about 7 million visitor IDs, and a person cannot choose from them by eye even if the delivery server shows them all at once. Therefore, the delivery server splits the list into pages of 100 entries in visitor ID order.

The delivery server reads the indexes of the monthly tables that contain the period in visitor ID order, skips events outside the period, and stops reading once it has 100 users. Therefore, for one page, the delivery server reads that month's events for about 100 users. In a test with data in which each user appears on 5 days a month and generates 30 events a day, the delivery server built one page of the list for a one-week period on a local environment in 42 milliseconds for the first page and 52 milliseconds for a page in the middle.

While reading these events, the delivery server also counts the events of each visitor ID and finds the occurrence time of the last one. Because the index already contains the occurrence times, the amount read stays the same. In a test with about 1.5 million events of 10,000 users in one month, the delivery server built one page in about 2 milliseconds on a local environment, both with and without the counts and times. The list is not in the order of the counts or the times, because the delivery server would have to aggregate the events of all of the about 7 million visitor IDs to find the first 100.

With this method, the process that records events stays as it is.

### Rejected alternative: Build a table of visitor IDs per day when recording

Another option is to add the pair of the event's occurrence date and visitor ID to a table of visitor IDs per day, in the transaction that records the event. With this table, the delivery server reads for one page only as many rows as the number of days on which about 100 users appeared in the period. In a test with about 10.2 million rows for one week, the delivery server built one page in about 1 millisecond on a local environment. However, with this method, each time the delivery server records an event, it performs one more insert into this table. The delivery server records about 30 million events a day, so the inserts also increase by about 30 million a day. About 29/30 of them duplicate an existing pair and are skipped, but each one still searches the index of the unique constraint.

Both methods meet the 10 seconds of N3. Therefore, we settle the trade-off by how often each process occurs. The process that records events occurs about 1,000 times per second at peak. In contrast, the process that shows the list occurs only when an engineer chooses a user. To keep the frequent recording process light, we choose to build the list from the index in visitor ID order.

## Detailed design

### Exported files

The delivery server exports one month of records split into files by the day of the occurrence time. By reading and exporting one day at a time, the delivery server keeps the export from occupying the disk that the writes use for long.

To find one day's rows, the delivery server puts a BRIN index on the occurrence time on each monthly table. A BRIN index holds only the minimum and maximum occurrence time for each range of consecutive pages of the table, so that PostgreSQL can skip the pages outside the range it reads ([PostgreSQL](https://www.postgresql.org/docs/current/brin.html)). The BRIN index increases the time to record events by about 4%. Recording 200,000 events in batches of 20 took 1.72 seconds in a table with only the other indexes, and 1.79 seconds with the BRIN index added. The export runs only once a month, but it reads the table in about 30 parts, one day at a time, so without this index it would read the entire table for one month about 30 times.

The file names are split into levels by date, such as events/year=2027/month=01/day=05.parquet. External tables in Amazon Athena and BigQuery can narrow the files they read by date from names in this form. The columns of the files are the same as those of the records in PostgreSQL.

The delivery server also writes a file without rows for a day without records. Therefore, an exported month has a file for every day, and a data platform can treat a day without a file as a day not yet exported. For the same reason, the first condition for dropping checks the files of all days.

### When to drop

Once a day, the delivery server checks whether there is a monthly table that it can drop. The delivery server drops a monthly table when both of the following hold.

1. The files for all days of that month have been exported.
2. 2 months have passed since the month ended.

For example, the delivery server drops the table for January 2027 on or after April 1, 2027 (UTC). Even right after the drop, PostgreSQL still holds the records from February 1, 2027 onward, so the records within 2 months of their occurrence always remain (N2). The delivery server records the exported days in a table in PostgreSQL, and checks this record before dropping.

The delivery server detaches a monthly table from the parent table with CONCURRENTLY before it drops the table. A detach without CONCURRENTLY takes an ACCESS EXCLUSIVE lock on the parent table, so it makes the writes of events wait until the detach finishes. A detach with CONCURRENTLY takes a SHARE UPDATE EXCLUSIVE lock on the parent table, so it does not make the writes wait ([PostgreSQL](https://www.postgresql.org/docs/current/sql-altertable.html)). This detach proceeds in two transactions, so if the delivery server stops halfway, the table remains pending detach. On the next run, the delivery server checks for this state, completes the detach with FINALIZE, and then drops the table.

### Range shown

For R1, the delivery server accepts only periods whose dates are within 2 months. For R2, it shows only the records within 2 months of their occurrence. PostgreSQL holds up to about one month of records older than 2 months, but by aligning the range shown to 2 months, the delivery server keeps the result for the same period from changing depending on whether it has dropped a monthly table.

### Order in which events are shown

For R2, the delivery server shows the records of the specified visitor ID in descending order of occurrence time, and shows records with the same occurrence time in descending order of reception time. Because of resends, the order in which records are recorded can differ from the order in which they occurred. The following table shows an example in which the user's third event, add\_to\_cart, failed to send once and was resent. This event is recorded after the fourth event, page\_view, but R2 places it by its occurrence time.

| Recorded order | Occurrence time | Event name | Reception time | Shown order |
| --- | --- | --- | --- | --- |
| 1 | 10:00:00 | page\_view | 10:00:01 | 4 |
| 2 | 10:00:42 | page\_view | 10:00:43 | 3 |
| 3 | 10:03:50 | page\_view | 10:03:51 | 1 |
| 4 | 10:01:15 | add\_to\_cart | 10:04:30 | 2 |

### Period and time zone

The period in R1 is specified as dates in the time zone configured on the delivery server. The boundaries of the monthly tables are the start of each month in UTC. This keeps the table boundaries the same even if the time zone setting changes.

If the request has no period, the delivery server uses the 7 days up to today in that time zone, and returns the first and last day with the list. The browser does not choose these days, because today on the operator's device can differ from today on the delivery server.

### DEFAULT partition

The delivery server creates only monthly tables, and lets the write of a row that fits no monthly table fail. If a table that receives such rows (a DEFAULT partition) exists, PostgreSQL checks, when a new monthly table is created, that the DEFAULT partition contains no rows for that month ([PostgreSQL](https://www.postgresql.org/docs/current/sql-createtable.html)). If the DEFAULT partition contains rows for that month, the monthly table for that month cannot be created.

### Viewing pages

For now, engineers are the ones who view the records. A screen that the marketer can open directly is handled in a later feature.

The delivery server exposes the pages for R1 and R2 only on the loopback address (127.0.0.1), on a port separate from the port that receives events. An engineer uses port forwarding over SSH or AWS Systems Manager to forward this port to their own machine and opens the pages there. The pages have no authentication, so only people who can log in to the server can open them.

In addition, the delivery server accepts only requests whose Host header has a loopback address as the host name. This prevents another website that the engineer opens on their own machine from reading the forwarded page through DNS rebinding.

## References

- PostgreSQL, "[Table Partitioning](https://www.postgresql.org/docs/current/ddl-partitioning.html)", PostgreSQL Documentation
- PostgreSQL, "[CREATE TABLE](https://www.postgresql.org/docs/current/sql-createtable.html)", PostgreSQL Documentation
- PostgreSQL, "[ALTER TABLE](https://www.postgresql.org/docs/current/sql-altertable.html)", PostgreSQL Documentation
- PostgreSQL, "[BRIN Indexes](https://www.postgresql.org/docs/current/brin.html)", PostgreSQL Documentation
- Apache Parquet, "[Documentation](https://parquet.apache.org/docs/)"
- ISSOH, "[RDS for PostgreSQL の料金](https://www.issoh.co.jp/column/details/16916/)" (Price List of December 2, 2026)
- ISSOH, "[Amazon S3 Glacierとは？3クラスの取り出し時間と東京の料金・復元手順](https://www.issoh.co.jp/tech/details/15443/)" (November 2026)

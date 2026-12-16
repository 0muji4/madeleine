# DD: Recording events

## Background

PRD: Recording events requires the delivery server to record the events that arrive without loss (R1) and to record the same event as one event (R2). It also requires the delivery server to record events within 5 seconds of occurrence (N2), even when about 1,000 events per second arrive at peak (N1).

If the delivery server simply writes the events as they arrive, it cannot meet R1 and R2 at the same time. The SDK retains events and resends them until the delivery server returns success. Therefore, if the delivery server goes down after writing but before returning success, the SDK resends the same event and it arrives twice. Conversely, if the delivery server returns success before writing, the event is lost when the server goes down before writing.

The delivery server records events in PostgreSQL, which the existing system uses. The question this DD answers is how the delivery server should write the events that arrive to PostgreSQL, and when it should return success to the browser, to meet these requirements.

## Overview

The delivery server records events in the following order (Figure 1).

1. The delivery server receives events from the browser and removes events whose corrected occurrence time is more than 11 minutes before the reception time (Q1).
2. Within the processing of the request, the delivery server writes the request's events to PostgreSQL in one transaction (Q2).
3. In this transaction, the delivery server adds the event IDs to the table of event IDs from the last 15 minutes, and records only the events it could add, that is, events that arrived for the first time (Q1).
4. The delivery server returns success to the browser only after it commits.
5. Every minute, the delivery server deletes event IDs older than 15 minutes from the table (Q1).

![Figure 1: Architecture for recording events](images/dd-recording-1.svg)

Figure 1: Architecture for recording events. The items in parentheses are the design questions that determine each step.

Of this architecture, the following two points involve trade-offs between options and require decisions.

- Scope of duplicate detection (Q1, R2): The data used for detection does not keep growing with the records. In exchange, the delivery server removes events that occurred more than 11 minutes before the reception time.
- Architecture for accepting and recording (Q2, R1, N1, N2): The components stay as they are, and the delay until recording is only the time for sending and committing. In exchange, when PostgreSQL writes cannot keep up, requests fail and the browser resends.

## Q1 Scope of duplicate detection

To meet R2, the delivery server needs to determine whether the event ID of an arriving event is the same as the event ID of an event it has already recorded. The same event arrives two or more times because of resending, and it has the same event ID. The SDK stops resending an event 10 minutes after the event occurs.

### Chosen design: Detect using only the event IDs that arrived in the last 15 minutes

The delivery server stores the event IDs that arrived in the last 15 minutes in a PostgreSQL table. This table has a unique constraint on the event ID. In the transaction that records events, the delivery server first adds the event IDs to this table. An event ID that violates the unique constraint is not added, because of ON CONFLICT DO NOTHING in the INSERT statement ([PostgreSQL](https://www.postgresql.org/docs/current/sql-insert.html)). The delivery server records only the events it could add.

For this detection not to miss duplicates, the second arrival of the same event needs to come within 15 minutes of the first. Therefore, the delivery server removes events whose corrected occurrence time is more than 11 minutes before the reception time. The value of 11 minutes is the 10 minutes after which the SDK stops resending, plus 1 minute of margin for the error of the clock correction. A correct SDK sends only events within 10 minutes of occurrence, so this limit removes only events that arrive from something other than a correct SDK. The first arrival comes after the occurrence, so under this limit, the second arrival of the same event comes within 11 minutes of the first. The value of 15 minutes is these 11 minutes plus a margin.

The delivery server deletes event IDs older than 15 minutes. The table holds about 900,000 event IDs even at peak (1,000 per second × 900 seconds), and this number stays constant regardless of the volume of records.

The delivery server stores event IDs in PostgreSQL rather than in memory because resends arrive in a burst after the delivery server restarts. If the delivery server kept them in memory, the event IDs that arrived before the restart would be lost, and resent events would be recorded twice.

### Rejected alternative: Detect using all recorded event IDs

Another possible method puts a unique constraint on the event ID of the recorded event rows and detects duplicates by comparing against all recorded events. This method never misses duplicates no matter when a resend arrives, and it does not need to limit the occurrence time.

However, records remain until the organization decides to delete them, so the index for the unique constraint also keeps growing with the records. If the delivery server records 30 million events per day, as estimated in N1, it accumulates about 11 billion events in a year. If the event ID is a 16-byte UUID, the event IDs in the index alone amount to about 175 GB per year (11 billion × 16 bytes). Furthermore, UUIDs are random values, so every time the delivery server records an event, it updates an arbitrary position in the index. Once the index no longer fits in memory, every recording causes disk reads, which can make N1 hard to meet.

Duplicates can arrive only within 11 minutes of the first arrival. Nevertheless, this method keeps the event IDs of all periods for detection. Therefore, the design detects using only the event IDs that arrived in the last 15 minutes.

## Q2 Architecture for accepting and recording

PostgreSQL writes can temporarily fail to keep up. In that case, the delivery server either stores the accepted events somewhere else or refuses to accept them. Either way, the delivery server needs to record about 1,000 events per second at peak (N1) within 5 seconds of occurrence (N2) while still meeting R1.

### Chosen design: Record within the processing of the request

When the delivery server accepts a request, it records the events in that request to PostgreSQL as one transaction within the processing of the request. When recording finishes, the delivery server returns success to the browser. The browser sends the events within up to 1 second in a batch, so the number of transactions is at most the number of events. Even at peak, there are at most 1,000 transactions per second.

When PostgreSQL writes cannot keep up, or when PostgreSQL is down, the delivery server returns failure to the browser. The browser retains the failed events and resends them with increasing intervals. That is, the browser retains the events that are waiting to be recorded. To meet N1 with this design, PostgreSQL needs to be able to process the transactions at peak. A load test verifies this performance. In a local environment, when about 3,000 events per second, about 3 times the peak, were sent for 30 seconds, all requests succeeded, and the p99 response time was 168 milliseconds. However, the production servers differ from the local environment in disk write speed and amount of memory. Therefore, whether the delivery server can record about 1,000 events per second is to be verified again on servers of the same type as production.

### Rejected alternative: Put events in a queue before recording

Another possible method has the delivery server put accepted events in a queue (Kafka, Redis Streams, and so on) and return success, while a separate process takes events from the queue and records them in PostgreSQL. With this method, the delivery server can accept events even when PostgreSQL writes are temporarily delayed. However, to meet R1, the queue also needs persistence so that it does not lose accepted content. Therefore, there is one more persistent data store in addition to PostgreSQL. In addition, the delay from taking an event from the queue to recording it adds to the 5 seconds of N2. Furthermore, the delivery server, the queue, and PostgreSQL all run on the same single server. Therefore, if the server goes down, the queue goes down at the same time.

What the queue absorbs is the events during the periods when PostgreSQL writes temporarily cannot keep up. In the chosen design, the browser retains and resends the events from those periods. However, if the user closes the tab during such a period, those events are lost. As long as PostgreSQL can process the writes at peak, this situation is unlikely. Therefore, the design does not add components and records within the processing of the request. If the load test shows that PostgreSQL cannot process the writes at peak, this decision is to be revisited.

## Detailed design

### Recorded values

The delivery server records one event as a row with the following values. The example is an add-to-cart event that occurred in a browser whose clock was 3 minutes behind and that arrived as a resend after the delivery server resumed.

| Value | Example |
| --- | --- |
| Event ID | UUIDv4 generated by the SDK |
| Visitor ID | 128-bit random number issued by the delivery server |
| Event name | add\_to\_cart |
| Event parameters | item\_id=123, price=2980 |
| URL | /items/123 |
| Occurrence time | 10:01:15 (time corrected by the delivery server) |
| Reception time | 10:05:00 |

The reception time lets you check the delay from occurrence to recording (N2).

### When to return success

The delivery server returns success to the browser after it commits the transaction. PostgreSQL persists the written content at the time of the commit. The browser retains and resends events until success is returned. Therefore, no matter when the delivery server goes down, the event is recorded as one event. The following table shows how the example event above is recorded for each point at which the delivery server goes down.

| When the delivery server goes down | Browser behavior | Number of events recorded |
| --- | --- | --- |
| Before the commit | No response returns, so the browser resends after the delivery server resumes. The resent event is recorded. | 1 |
| After the commit, before returning the response | No response returns, so the browser resends after the delivery server resumes. The detection in Q1 identifies the resent event as the same event and removes it. | 1 |
| Does not go down | The browser receives success and deletes the event. | 1 |

The delivery server also returns success when the same event arrives a second time. This lets the browser delete the event and stop resending it.

### Recording within 5 seconds

The time from occurrence to recording is the sum of the wait for the browser to batch events, the time to send, and the time for the delivery server to commit the transaction. This wait is at most 1 second, so if sending and committing finish within 4 seconds, the design meets N2. However, events that occur while the delivery server is down are recorded through resends after it resumes, so they are recorded more than 5 seconds after occurrence.

### Deleting event IDs from the last 15 minutes

Every minute, the delivery server deletes event IDs older than 15 minutes. To select the rows to delete by reception time, the table has an index on the reception time.

### Number of connections to PostgreSQL

When the delivery server records within the processing of requests, it needs as many PostgreSQL connections as the number of requests it processes concurrently. PostgreSQL has an upper limit on the number of connections it accepts (max\_connections), and the default is typically 100 ([PostgreSQL](https://www.postgresql.org/docs/current/runtime-config-connection.html)). If the number of connections is not limited, the limit is exceeded when requests spike, and connections are refused. Therefore, the delivery server sets an upper limit on the number of connections to PostgreSQL and reuses connections, and requests that hit the limit wait for a connection to become free.

## References

- PostgreSQL, "[INSERT](https://www.postgresql.org/docs/current/sql-insert.html)", PostgreSQL Documentation
- PostgreSQL, "[Connections and Authentication](https://www.postgresql.org/docs/current/runtime-config-connection.html)", PostgreSQL Documentation

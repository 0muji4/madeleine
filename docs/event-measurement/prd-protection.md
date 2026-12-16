# PRD: Protecting event intake

## Background

Delivery conditions are based on recorded events, so correct records are a prerequisite for engagements that match user behavior. This product collects the events that occur on the website on the delivery server, records them, and retains them. The delivery server exposes the path that receives events without authentication. The SDK runs inside the website's pages, so anyone can build a request with the same form as the requests the SDK sends.

Therefore, a malicious sender can do two things. One is to send events with values that a genuine SDK never sends. For example, an event whose occurrence time is faked to be one year in the future always appears last when the user's events are arranged in order of occurrence. The other is to send a large volume of requests and use up the processing capacity of the delivery server. Even without malice, the same thing happens when a page with a bug repeatedly sends the same request.

That is, the current intake cannot reject requests from anything other than a genuine SDK. Therefore, when faked events or a large volume of requests arrive, the recording of genuine users' events is impaired. To solve this problem, we introduce validation of the received values and a limit on the volume of requests into the delivery server's event intake.

## Requirements

### Functional requirements

#### R1 The delivery server does not record events with values that a genuine SDK never sends.

Events from a genuine SDK meet conditions on each of the source page, the occurrence time, and the visitor ID. For example, the SDK does not send events more than 10 minutes after they occur, so the occurrence time of a genuine event is later than 10 minutes before the time of reception. An event that does not meet these conditions either has values faked by the sender or was sent by something other than the SDK. If the delivery server records such events, the sequence of events for each user disagrees with the user's actual behavior.

### Non-functional requirements

#### N1 The delivery server keeps accepting requests without stopping, even when a large volume of requests arrives.

If the delivery server stops, the events of all users go unrecorded until it restarts. On the other hand, while a large volume of requests is arriving, delays in recording genuine users' events are unavoidable. The SDK resends an event for up to 10 minutes after it occurs when the delivery server cannot accept it. Therefore, if the large volume of requests ends within 10 minutes, the events during that time are recorded through resends.

## Out of scope

- Limiting requests per IP address. The setup in front of the delivery server (whether there is a load balancer or a CDN) differs from organization to organization, and how to determine the sender's IP address also depends on that setup. Therefore, the organization configures this limit in the reverse proxy or WAF in front of the delivery server.
- A large volume of requests that lasts more than 10 minutes, and the disk exhaustion it causes. The organization prepares for these by blocking in front of the delivery server and by monitoring disk usage.

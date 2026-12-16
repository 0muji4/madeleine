# DD: Protecting event intake

## Background

PRD: Protecting event intake requires the delivery server not to record events with values that a genuine SDK never sends (R1), and to keep accepting requests without stopping, even when a large volume of requests arrives (N1).

The delivery server exposes the path that receives events without authentication, and anyone can build a request with the same form as the requests the SDK sends. Therefore, the delivery server cannot trust the sender of a request. The question this DD answers is what the delivery server validates in the requests it receives, and in what unit and how it limits the volume it accepts.

## Overview

The delivery server handles a received request in the following order.

1. If the number of requests being processed concurrently across the whole intake has reached the limit, the delivery server returns 503 (Q2).
2. The delivery server counts requests per visitor ID in the cookie over 1 minute, and returns 429 for requests over the limit (Q1).
3. The delivery server validates the Origin header, the body size, the visitor ID format, and the occurrence time of each event, and records only events with values that a genuine SDK can send (R1).
4. The SDK resends the events of rejected requests at increasing intervals.

In this design, the following two points involve a trade-off between alternatives and require a decision.

- How to count the accepted volume (Q1, N1): The delivery server can keep accepting requests from many users who share an IP address. In exchange, only the limit across the whole intake stops a sender that fakes visitor IDs.
- How to set the limit across the whole intake (Q2, N1): The limit value needs no tuning even though server performance differs from organization to organization. In exchange, when slow requests occupy the concurrency slots, the number of requests the delivery server can accept decreases.

## Q1 How to count the accepted volume

To meet N1, the delivery server needs to set a limit on the number of requests it accepts, and to reject requests over the limit without processing them. The SDK resends the events of rejected requests for up to 10 minutes after they occur. Therefore, as long as the delivery server does not keep rejecting a genuine user's requests for more than 10 minutes, those events are recorded. The unit of counting determines whose requests are rejected.

### Chosen design: Count per visitor ID and across the whole intake

The delivery server counts requests at two levels. The first level is the count per visitor ID. The delivery server accepts up to 300 requests per minute for each visitor ID from requests that have a visitor ID in the cookie, and returns 429 for requests beyond that. Requests without a visitor ID in the cookie, such as the first request from a new user, are counted only at the second level. The SDK spaces the requests it sends from one tab at least 0.5 seconds apart, and sends without waiting for this interval only when the tab becomes hidden (DD: In-session delivery conditions). Therefore, the requests one tab sends in 1 minute are the 120 sent at intervals plus one for each time the tab became hidden. 300 is the 240 requests for two tabs open in the same browser plus 60 requests that allow for the tab becoming hidden once per second. With this limit, even when a page with a bug repeatedly sends the same request, the delivery server rejects only that browser's requests.

The second level is the number of requests processed concurrently across the whole intake (Q2). The visitor ID is a value that the sender puts in the cookie and sends. Therefore, a sender that fakes visitor IDs can bypass the first-level limit. Even in this case, the delivery server keeps accepting requests because of the second-level limit. Major analytics services also count at the same two levels. For example, Amplitude sets a limit per user or device and a limit per project ([Amplitude](https://amplitude.com/docs/apis/analytics/http-api-batching-retries)).

This method has a cost from fake visitor IDs. To keep the memory that holds the per-visitor-ID counts within a fixed amount, the delivery server counts at most 100,000 visitor IDs per minute. After reaching that limit, it rejects requests with visitor IDs that it has not counted yet. Therefore, if a sender generates and sends a large number of fake visitor IDs in the correct format, requests from genuine users who have not been counted yet are also rejected until that minute ends. The SDK resends the rejected events, so if this sending stops within 10 minutes, those events are recorded.

### Rejected alternative: Count per IP address

Another option is to count per sender IP address. With this method, the delivery server can stop even a sender that fakes visitor IDs, as long as the sender sends from one IP address. However, on mobile phone networks, many subscribers sometimes share one IP address ([Cloudflare](https://blog.cloudflare.com/detecting-cgn-to-reduce-collateral-damage/)). Therefore, a per-IP-address limit also rejects, all together, the requests of genuine users who share one IP address. The events of the rejected requests are not recorded even after 10 minutes, as long as the other subscribers sharing the IP address keep sending. This violates N1. In addition, if there is a load balancer in front of the delivery server, the sender as seen from the delivery server is the load balancer. To determine the sender's IP address, each organization needs to configure the delivery server to match how the front end handles the X-Forwarded-For header.

### Rejected alternative: Count by signed visitor ID and by IP address

Another option is for the delivery server to sign visitor IDs, count per visitor ID only the visitor IDs with a valid signature, and count requests without a visitor ID per IP address. With this method, the sender cannot fake visitor IDs. However, a sender that sends a request without a visitor ID receives a new visitor ID. Therefore, a sender that collects valid visitor IDs over time can bypass the first-level limit. Furthermore, this method adds signing key management, and requests without a visitor ID keep the same problems as counting per IP address.

## Q2 How to set the limit across the whole intake

The limit across the whole intake lets the delivery server keep returning responses to the requests it is processing when more requests arrive than the delivery server and PostgreSQL can handle (N1). The delivery server runs on servers that the organization provides, so server performance differs from organization to organization.

### Chosen design: Limit the number of requests processed concurrently

The delivery server processes at most 4 times the PostgreSQL connection limit in concurrent requests, and returns 503 without waiting for requests beyond that. Requests beyond the PostgreSQL connection limit wait for a connection to become free (DD: Recording events). By keeping the waiting requests to at most 3 per connection, the delivery server keeps returning responses to the requests it is processing, even when a large volume of requests arrives.

Under this limit, the number of requests accepted per second changes with the speed of the server. If the server is fast, each request finishes sooner and frees its slot sooner, so the delivery server accepts many requests. If the server is slow, it accepts fewer. Therefore, the same limit value works even though server performance differs from organization to organization.

With this method, when requests that send their body slowly occupy the slots, the number of requests the delivery server can accept decreases. The delivery server sets time limits on reading and writing requests to prevent such requests from occupying the slots indefinitely ("Time limits on reading and writing" in Detailed design).

### Rejected alternative: Limit the number of requests per second

Another option is to set a limit on the number of requests accepted per second across the whole intake. nginx's limit\_req limits requests with this method ([nginx](https://nginx.org/en/docs/http/ngx_http_limit_req_module.html)). With this method, the number of requests accepted per second is evident directly from the limit value.

However, the limit value must be set lower than the number of requests the server can process per second, and for that, each organization needs to measure its server's processing capacity. If the value is too high, requests in process pile up when PostgreSQL writes cannot keep up, and the delivery server can no longer return responses. This violates N1. If the value is too low, the delivery server rejects genuine users' requests even when the server has spare capacity. Therefore, we choose to limit the number of requests processed concurrently.

## Detailed design

### Validating the Origin header

The delivery server accepts only requests whose Origin header value matches the origin of the website. Browsers add the Origin header even to same-origin POST requests ([MDN](https://developer.mozilla.org/ja/docs/Web/HTTP/Reference/Headers/Origin)). With this check, even if a page on another site makes the user's browser send events, the delivery server rejects that request. However, programs other than browsers can fake the Origin header value. Therefore, the delivery server also validates the event values.

### Body size limit

The delivery server rejects a request whose body exceeds 64 KiB before it finishes reading the body. The body the SDK sends is 64 KiB or less because of the keepalive limit (DD: Collecting events). This limit prevents a sender that keeps sending large bodies from using up the delivery server's memory (N1).

### Validating the occurrence time

The delivery server excludes events whose corrected occurrence time is later than 1 minute after the reception time. DD: Recording events decided to exclude events earlier than 11 minutes before the reception time. The corrected occurrence time of an event from a genuine SDK falls at or before the reception time. The 1 minute is a margin for the error in clock correction. If the delivery server records an event faked with a future time, that event always appears last when the user's events are arranged in order of occurrence.

The delivery server excludes only the events out of range, records the other events in the same request, and returns success. If the delivery server failed the whole request, the browser would also delete the genuine events in the same request.

### Validating the visitor ID format

If the visitor ID in the cookie is not in the format the delivery server issues (26 characters consisting of uppercase letters and the digits 2 to 7), the delivery server issues a new visitor ID. With this check, even if the sender puts an arbitrary string in the cookie and sends it, the delivery server records the visitor ID it issued instead of that string.

### Time limits on reading and writing

The delivery server sets time limits on reading requests and writing responses. This makes a request that keeps sending its body slowly give up its connection and its concurrency slot after a fixed time.

In addition, the delivery server sets the time until it closes an idle connection (the idle timeout) longer than the idle timeout of the load balancer in front of it. The idle timeout of an AWS ALB is 60 seconds by default ([AWS](https://docs.aws.amazon.com/elasticloadbalancing/latest/application/edit-load-balancer-attributes.html)). If the delivery server closes a connection first, the ALB may send a request on that connection and return 502 to the client ([AWS](https://docs.aws.amazon.com/elasticloadbalancing/latest/application/edit-load-balancer-attributes.html)). The setup in front of the delivery server differs from organization to organization, so the delivery server takes this value from its configuration.

## References

- MDN, "[Origin header](https://developer.mozilla.org/ja/docs/Web/HTTP/Reference/Headers/Origin)"
- Amplitude, "[Batch and retry HTTP V2 API requests](https://amplitude.com/docs/apis/analytics/http-api-batching-retries)"
- Cloudflare, "[One IP address, many users: detecting CGNAT to reduce collateral effects](https://blog.cloudflare.com/detecting-cgn-to-reduce-collateral-damage/)"
- nginx, "[Module ngx\_http\_limit\_req\_module](https://nginx.org/en/docs/http/ngx_http_limit_req_module.html)"
- AWS, "[Edit attributes for your Application Load Balancer](https://docs.aws.amazon.com/elasticloadbalancing/latest/application/edit-load-balancer-attributes.html)", Elastic Load Balancing User Guide

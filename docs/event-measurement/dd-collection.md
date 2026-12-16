# DD: Collecting events

## Background

PRD: Collecting events requires the website to send page views and custom events (R1, R2), to send only the query parameters that may be recorded (N4), and to attach the same visitor ID to events from the same browser (R3). It also requires that, even when the delivery server goes down, the website works as usual (N1) and does not lose events that occur during the outage or just before a page closes (N2, N3).

These requirements need to be met inside the browser. However, the browser is a place where events and visitor IDs are easily lost. The delivery server goes down during updates and failures, and users can close a page at any time. Furthermore, Safari's ITP can limit the retention period of values left in the browser to 7 days.

The question this DD answers is what the browser and the delivery server should send, in which format, and what they should retain where, so that the product can collect events from such a browser while meeting these requirements.

## Overview

The SDK and the delivery server handle events in the order shown in Figure 1.

1. The SDK receives page views and custom events and attaches an event ID and an occurrence time to each. The SDK compares only the path and the query of the URL, and measures a page view when either one changes (Q1). The SDK keeps only the query parameters that the website specifies in the URL (Q2).
2. The SDK stores events in sessionStorage until they are sent successfully.
3. The SDK batches the events that occur within up to 1 second (Q4), encodes them into a binary format defined in `.proto` (Q5), and sends them to a path on the same origin as the website (Q3).
4. The website's load balancer forwards requests to that path to the delivery server (Q3).
5. The delivery server receives the events and writes the visitor ID with Set-Cookie in the response (Q3).
6. The SDK checks the delivery server's response and decides whether to delete or resend the stored events.

Because the SDK is built into the website as an npm package, it keeps running in the page and keeps retaining events while the delivery server is down (Q6).

![Figure 1: Architecture for collecting events](images/dd-collection-1.svg)

Figure 1: Architecture for collecting events. The upper row shows the processing that the SDK performs in the website's page, and the lower row shows the processing on the server side. The items in parentheses are the design questions and requirements that determine each step.

Of this architecture, the following six points involve trade-offs between options and require decisions.

- Detecting URL changes (Q1, R1): In exchange for preventing page views from increasing on in-page link navigation, the SDK treats screen transitions of SPAs that switch screens with the fragment as the same page view.
- Handling URL queries (Q2, R1, N4): Websites that distinguish pages by query need to specify those parameters. In exchange, unexpected values, such as password reset tokens, are removed by default.
- Event destination and how to write the visitor ID (Q3, R3): The design works regardless of how the website's servers are built. In exchange, some Safari users receive a new visitor ID when they return after 8 days or more.
- Whether to send in batches (Q4): Sending is delayed by up to 1 second. In exchange, the number of requests decreases.
- Event format (Q5): Reading the sent content requires deserialization. In exchange, the body is about half to 60% of the size of JSON.
- How to distribute the SDK (Q6, N1, N2): Updating the SDK requires a website release. In exchange, even pages opened while the delivery server is down retain events and can resend them after the server resumes.

## Q1 Detecting URL changes

R1 requires measuring which pages a user viewed and in what order. Therefore, the SDK needs to count SPA screen transitions as page views and treat navigation within the same page as the same page view. However, both SPA screen transitions and in-page link navigation change the URL.

### Chosen design: Compare the path and the query

The SDK detects changes by comparing only the path and the query of the URL, and excludes the fragment (the part after #) from the comparison. In-page link navigation changes only the fragment. Therefore, with this comparison, in-page link navigation is treated as the same page view. In exchange, screen transitions of SPAs that switch screens with the fragment are also treated as the same page view.

### Rejected alternative: Include fragment changes in the comparison

Another possible method includes fragment changes in the comparison. With this method, the SDK can also measure screen transitions of SPAs that switch screens with the fragment. However, the SDK also measures in-page link navigation as separate page views. As a result, on pages with links to a table of contents or headings, the SDK counts more page views than actually occur.

With either method, part of the measurement that R1 requires becomes incorrect. The design compares the path and the query because SPAs that switch screens with the fragment are considered rare. For example, Vue Router recommends HTML5 mode, which uses the History API, and states that hash mode, which uses the fragment, has a bad impact on SEO ([Vue Router](https://router.vuejs.org/guide/essentials/history-mode)).

## Q2 Handling URL queries

On websites that distinguish product pages by query, as in `/items?id=123`, "which product page the user viewed", which R1 requires, appears only in the query. However, URL queries can contain secret values, such as password reset tokens, and personal information, such as email addresses. N4 requires sending only the query parameters that the operator decides may be recorded.

### Chosen design: Send only the specified query parameters

The SDK keeps in the URL only the query parameters that the website specifies at initialization, and removes the others before sending. If nothing is specified, the SDK removes the whole query. Parameters that the website's developers did not anticipate are removed by default, so this design meets N4. The cost of this design is that websites that distinguish pages by query must specify those parameters. If the website forgets to specify them, the product records pages of different products as the same URL.

### Rejected alternative: Send after removing the specified query parameters and email addresses

Another possible method removes only the query parameters that the website specifies and values that look like email addresses before sending. GA4's data redaction uses this method ([Google](https://support.google.com/analytics/answer/6366371?hl=ja)). With this method, the whole query remains even without any configuration. However, the website's operator needs to know in advance the names of the parameters to remove. For example, if a password reset token appears in the URL under the name t and the operator forgets to specify t, the product records the token. This violates N4.

### Rejected alternative: Send after removing the whole query

Another possible method removes the whole query and sends only the path. This method needs no configuration and meets N4. However, on websites that distinguish product pages by query, the product can no longer tell which product page the user viewed. This violates R1.

## Q3 Event destination and how to write the visitor ID

To meet R3, the visitor ID needs to remain in the browser even when a user returns after several days. However, Safari's ITP (Intelligent Tracking Prevention) limits the retention period of a cookie to 7 days depending on how the cookie is written and on the IP address of the response that wrote it. When the retention period is 7 days, Safari users who return after 8 days or more receive a new visitor ID. That is, the retention period of the visitor ID depends on where the delivery server receives events and how it writes the visitor ID.

### Chosen design: Receive at a path on the same origin as the website, and have the delivery server write with Set-Cookie

The SDK sends events to a path on the same origin as the website (for example, example.com/madeleine/). The website's load balancer forwards requests to this path to the delivery server. The delivery server writes the visitor ID with Set-Cookie in its response. Since Safari 16.4, Safari also limits the retention period of cookies written with Set-Cookie to 7 days if the IP address of the response that wrote the cookie does not match the IP address of the page. Safari compares the first 16 bits for IPv4 and the first 64 bits for IPv6 ([WebKit](https://lists.webkit.org/pipermail/webkit-changes/2022-October/277810.html)). With this design, the page and the events pass through the same load balancer, so in most cases the IP address of the response that writes the cookie matches that of the page.

However, the two IP addresses do not always match. An AWS ALB has a node in each enabled Availability Zone, and DNS returns the IP addresses of those nodes ([AWS](https://docs.aws.amazon.com/ja_jp/elasticloadbalancing/latest/userguide/how-elastic-load-balancing-works.html)). If the browser sends events over a connection to a different node from the page, the IP address of that response may not match the page. Therefore, the delivery server rewrites the visitor ID in every response. Under the cookie specification, writing a cookie with the same name, domain, and path replaces the old cookie with the new one ([RFC 6265](https://rfc-editor.org/rfc/rfc6265)). Therefore, even if a non-matching response writes the cookie and the retention period becomes 7 days, the retention period returns to its original length when the next matching response writes it. Whether Safari behaves according to this specification is to be verified in Safari during implementation.

Under this assumption, the visitor ID changes only when the IP address does not match in the last response of a Safari user's last visit and that user returns after 8 days or more. This design fails to meet R3 only in this case. In exchange, any website can adopt it, regardless of how its servers are built, as long as a load balancer or CDN can forward the path.

With this design, the delivery server issues and writes the visitor ID. Therefore, if another event from the same browser arrives before the first response returns, the delivery server issues a different visitor ID for that event as well, and one browser is split into two users. To prevent this, the SDK waits to send the next events on each page until the response to the first request returns. This wait is one network round trip, and it is the cost of having the delivery server write the visitor ID.

### Rejected alternative: The website's server writes Set-Cookie in the page response

Another possible method has the server that returns the website's pages write the visitor ID cookie in the HTML response. Snowplow added support for this method (ID Service) to avoid the Safari 16.4 limit ([Snowplow](https://snowplow.io/blog/snowplows-new-id-service-support)). Because the page response writes the cookie, the IP addresses always match, and this method always meets R3.

However, this method requires adding cookie-writing logic to the code of the website's server. Websites that serve pages as static files need to prepare something separate for this, such as logic that runs on the CDN. The product provides the SDK and the delivery server, and how websites' servers are built differs from organization to organization. Therefore, the design adopts the chosen design, which does not depend on how the website's servers are built.

### Rejected alternative: Receive on a subdomain and write with Set-Cookie

Another possible method exposes the delivery server on a subdomain of the website (for example, collect.example.com) and writes the visitor ID with Set-Cookie. This setup is common with server-side GTM, and it lets the delivery server be exposed without changing the website's load balancer.

However, the delivery server runs at a different address from the website, so the first 16 bits of the two IP addresses do not always match. If they do not match, every response that the delivery server writes sets the retention period to 7 days, and unlike the chosen design, the retention period never returns to its original length. Therefore, Safari users who return after 8 days or more always receive a new visitor ID. This violates R3.

### Rejected alternative: A browser script writes the visitor ID

Another possible method has the SDK write the visitor ID to a cookie or localStorage. This method works wherever the delivery server is placed. However, in Safari, the retention period of cookies written by scripts is at most 7 days ([Web Tantousha Forum](https://webtan.impress.co.jp/e/2019/03/07/32041)). Furthermore, when Safari is used for 7 days without the user interacting with the site, Safari deletes all script-writable storage, including localStorage ([WebKit](https://webkit.org/?p=10218)). Therefore, Safari users who return after 8 days or more always receive a new visitor ID. This violates R3.

## Q4 Whether to send in batches

The product aims to show events within 5 seconds of occurrence. If the SDK sends multiple events in a batch, the wait for batching directly becomes a delay in sending.

### Chosen design: Send the events within up to 1 second in a batch

When an event occurs, the SDK batches it with the events that occur within 1 second from then and sends them in one request. One user's events can occur in quick succession. For example, right after a page opens, a page\_view and several custom events can occur at the same time. If 5 events occur at the same time, sending them in a batch turns 5 requests into 1. The number of requests that the delivery server accepts decreases accordingly. If this wait is 1 second, 4 of the 5 seconds remain for sending and recording.

Even when the page is closed while the SDK waits to send a batch, the SDK sends when the page becomes hidden, so the design meets N3.

### Rejected alternative: Send events one at a time

Another possible method sends each event as soon as it occurs. With this method, there is no delay from waiting for a batch, and events reach the delivery server as early as possible. However, events that occur in quick succession are also sent in separate requests, so the number of requests that the delivery server accepts does not decrease. A 1-second delay is small compared with the 5-second target, so the design sends in batches.

## Q5 Event format

The event format must not diverge between Go in the delivery server and TypeScript in the SDK. Therefore, the event format is defined as a schema in one place, and the types for each language are generated from that definition. In addition, sending events happens every time a user views or interacts with a page.

### Chosen design: Define in `.proto` and send as binary

The product defines the event format with Protocol Buffers, and the SDK sends events in its binary format (the message definition is in "Event format" in the detailed design). The following table shows the size of the request body that sends one event. In both formats, the event ID is a 36-character UUID string and times are integers in milliseconds.

| Event | JSON (bytes) | Protocol Buffers binary (bytes) |
| --- | --- | --- |
| add\_to\_cart (item\_id=123, price=2980) | 196 | 111 |
| page\_view | 166 | 77 |

The binary body is about half to 60% of the size of JSON. The SDK sends events with fetch with keepalive specified, and that body is limited to 64 KiB ([MDN](https://developer.mozilla.org/en-US/docs/Web/API/RequestInit)). Because the body is smaller, more events fit in one request, and the body that the delivery server reads is also smaller.

With this design, the Protocol Buffers library and the generated code are added to the SDK. With protobuf-es, the browser bundle containing the library and the generated code for a small schema is under 19 KB after gzip ([Buf](https://buf.build/blog/protobuf-es-performance)). In addition, reading the sent content in the browser's developer tools requires a way to deserialize it.

### Rejected alternative: Send as JSON

Other possible methods send the types defined in `.proto` in the JSON format that proto3 defines, or define the format with OpenAPI (JSON Schema) and send JSON. A definition in OpenAPI can also generate Go and TypeScript types. With either definition, the types are generated from one place, so the format does not diverge between the delivery server and the SDK. In addition, developers can read the sent content as is in the developer tools.

However, the body has the JSON sizes in the table above, about 1.8 to 2.2 times the binary size. The delivery server reads this body every time it receives events. Being able to read the sent content is useful during development. Even so, to keep the frequent sending process light, the design sends binary.

## Q6 How to distribute the SDK

N1 and N2 assume that the SDK keeps running in the page while the delivery server is down. Whether the SDK meets this assumption depends on where the website loads the SDK's code from.

### Chosen design: Distribute as an npm package and build it into the website

The product distributes the SDK as an npm package. The website builds the SDK together with its own code and serves it from its own servers or CDN. Therefore, even when the delivery server is down, a browser that opens the page can load the SDK. The SDK retains events that occur during the outage and resends them after the delivery server resumes (N2).

With this design, to update the SDK, the website needs to build with a new version of the SDK and release it. Therefore, events also reach the delivery server from old versions of the SDK. The `.proto` definition from Q5 absorbs the format differences between versions. Protocol Buffers identifies fields by number, so if a field is added without changing existing numbers, the new type can read messages written with the old type ([Protocol Buffers](https://protobuf.dev/programming-guides/proto3/)).

### Rejected alternative: Load from a path on the delivery server with `<script>`

Another possible method has the website load an SDK file placed at a path on the delivery server with `<script>`. Matomo, a self-hosted analytics tool, uses this method to have the browser load matomo.js from the Matomo server ([Matomo](https://matomo.org/faq/faq_19087/)). With this method, updating the SDK does not need to wait for a website release.

However, pages opened while the delivery server is down cannot load the SDK file. If the browser has not cached the file, the SDK does not run on that page. Therefore, events that occur on that page during the outage are neither retained nor resent. This violates N2. In addition, on a page where the SDK is not loaded, an error occurs when the website's code calls the function that sends a custom event. To prevent this and meet N1, the website's pages need a separate mechanism that queues calls made before the SDK loads.

## Detailed design

### Event occurrence

The SDK measures a page view when a page opens and when the URL changes because an SPA switches screens (R1). When an SPA switches screens, it rewrites the URL with pushState() or replaceState() of the History API ([Google Analytics](https://developers.google.com/analytics/devguides/collection/ga4/single-page-applications?hl=ja)). In addition, when a user uses the browser's back and forward buttons, a popstate event occurs. Therefore, the SDK checks the URL on these three triggers and measures a page view if the URL has changed. The SDK determines whether the URL has changed with the method decided in Q1. In addition, when the browser restores a page from the bfcache on "back" or "forward", the page's scripts are not reloaded and popstate does not occur ([web.dev](https://web.dev/articles/bfcache)). Therefore, the SDK also measures a page view when it detects a restore with the pageshow event. For custom events, the website's code passes the event name and event parameters to the SDK (R2).

The SDK determines whether the URL has changed using the URL before it removes the query parameters that are not recorded. Therefore, even when only parameters that are not recorded change, the SDK measures a page view, and the product records it with the same URL as the previous page view.

### Event format

The message that the SDK sends in one request is defined in the following `.proto`. Event parameter values mix strings, such as product IDs, and numbers, such as prices (R2). Therefore, a value is represented by a type that holds exactly one of a string, an integer, a floating-point number, or a boolean. The visitor ID is not included in the message; the delivery server attaches it from the cookie (Q3).

```proto
syntax = "proto3";

// A batch of events that the SDK sends in one request
message CollectRequest {
  int64 sent_at_ms = 1;          // Sending time (browser clock, milliseconds)
  repeated Event events = 2;
}

message Event {
  string event_id = 1;           // UUIDv4
  string name = 2;               // page_view, add_to_cart, etc.
  map<string, Value> params = 3; // Event parameters
  string url = 4;                // URL with only the specified query parameters kept (Q2)
  int64 occurred_at_ms = 5;      // Occurrence time (browser clock, milliseconds)
}

// An event parameter value. Holds exactly one of the following
message Value {
  oneof kind {
    string string_value = 1;
    int64 int_value = 2;
    double double_value = 3;
    bool bool_value = 4;
  }
}
```

### Event ID and occurrence time

With the resending in N2, the same event can arrive twice. However, when a user adds the same product to the cart twice, two events with the same content also arrive. These two cases cannot be distinguished by content alone. Therefore, the SDK attaches a unique event ID when an event occurs, and sends the same event ID when resending. The event ID is a UUIDv4, which contains 122 random bits. The SDK in each browser generates event IDs without coordinating with other browsers. Therefore, the random part needs to be long enough that events from different browsers do not share an event ID.

The SDK records the occurrence time with the browser's clock. This is because, if the time when the delivery server receives an event were used as the occurrence time, an event resent under N2 would have a time up to 10 minutes late. However, the browser's clock is not always correct. Therefore, the SDK also sends the sending time, and the delivery server treats the difference between the reception time and the sending time as the clock skew and corrects the occurrence time. For example, suppose that, in a browser whose clock is 3 minutes behind, an event occurs at 09:58:15 by the browser's clock and is sent at 10:02:00. If the delivery server receives it at 10:05:00, the skew is 3 minutes (10:05:00 − 10:02:00), and the corrected occurrence time is 10:01:15 (09:58:15 + 3 minutes). The corrected occurrence time retains an error that makes it later than the actual time by the time the sending took.

### Retention until sending succeeds

The SDK stores events in sessionStorage until they are sent successfully. sessionStorage is per-tab storage that persists across page navigation within the same tab and is cleared when the tab closes ([MDN](https://developer.mozilla.org/ja/docs/Web/API/Window/SessionStorage)). Therefore, even if the user navigates to another page while the delivery server is down, the SDK can resend the events (N2). If the SDK stored events in localStorage, it could also resend them on the next visit, but that resending goes beyond what N2 requires. When the delivery server returns no response, or returns a response that indicates it temporarily cannot accept the request (408, 429, 5xx), the SDK resends with increasing intervals. When the delivery server returns a response that indicates any other failure (such as 400), resending would not be accepted either, so the SDK deletes those events. The SDK also deletes events more than 10 minutes after they occurred.

### Sending

The SDK sends events with fetch with keepalive specified. A request with keepalive specified is not aborted even if the page that sent it closes ([MDN](https://developer.mozilla.org/en-US/docs/Web/API/RequestInit)). navigator.sendBeacon, an API with the same purpose, returns only whether the browser was able to add the transmission to its queue ([Chrome for Developers](https://developer.chrome.com/blog/send-beacon-data-in-chrome-39?hl=ja)). Therefore, with sendBeacon, the SDK cannot know whether the delivery server received the events, and cannot decide on resending under N2.

Firefox added support in version 133 (November 2024), so all major browsers support keepalive ([MDN](https://developer.mozilla.org/en-US/Firefox/Releases/133)). The SDK limits the amount of events it sends at once so that the body fits within the 64 KiB limit described in Q5.

When the tab becomes hidden, the SDK sends the stored events without waiting for a batch. The most reliable way to send data when leaving a page is to send it on the visibilitychange event ([MDN](https://developer.mozilla.org/ja-JP/docs/Web/API/Navigator/sendBeacon)). Therefore, events just before the user moves to another page or closes the tab are also sent (N3).

The SDK returns control immediately after it starts sending. Therefore, even if the delivery server returns no response, page display and interactions continue (N1).

### Issuing visitor IDs

When an event arrives from a browser that has no visitor ID, the delivery server issues a 128-bit random number as the visitor ID. The delivery server uses a 128-bit random number so that it issues different visitor IDs to different browsers without checking against visitor IDs it has already issued.

## References

- Philip Walton, Barry Pollard, "[Back/forward cache](https://web.dev/articles/bfcache)", web.dev
- Google, "[Measure single-page applications](https://developers.google.com/analytics/devguides/collection/ga4/single-page-applications?hl=ja)", Analytics developer guides
- MDN, "[Window: sessionStorage property](https://developer.mozilla.org/ja/docs/Web/API/Window/SessionStorage)"
- MDN, "[Firefox 133 release notes for developers](https://developer.mozilla.org/en-US/Firefox/Releases/133)"
- Chrome for Developers, "[Send beacon data in Chrome 39](https://developer.chrome.com/blog/send-beacon-data-in-chrome-39?hl=ja)"
- MDN, "[Navigator: sendBeacon() method](https://developer.mozilla.org/ja-JP/docs/Web/API/Navigator/sendBeacon)"
- Takamichi Yanai, Web Tantousha Forum editorial team, "[Apple introduces ITP 2.1: retention of JavaScript-set cookies limited to 7 days, and how to respond](https://webtan.impress.co.jp/e/2019/03/07/32041)", Web Tantousha Forum
- Wenson Hsieh, "[Cap cookie lifetimes to 7 days for responses from third party IP addresses](https://lists.webkit.org/pipermail/webkit-changes/2022-October/277810.html)", webkit-changes
- AWS, "[How Elastic Load Balancing works](https://docs.aws.amazon.com/ja_jp/elasticloadbalancing/latest/userguide/how-elastic-load-balancing-works.html)", Elastic Load Balancing User Guide
- A. Barth, "[RFC 6265: HTTP State Management Mechanism](https://rfc-editor.org/rfc/rfc6265)", IETF
- Snowplow, "[Snowplow's New ID Service Support: Avoid the impact of ITP on cookie expiration](https://snowplow.io/blog/snowplows-new-id-service-support)"
- John Wilander, "[Full Third-Party Cookie Blocking and More](https://webkit.org/?p=10218)", WebKit
- MDN, "[RequestInit](https://developer.mozilla.org/en-US/docs/Web/API/RequestInit)"
- Buf, "[Protobuf-ES performance](https://buf.build/blog/protobuf-es-performance)"
- Protocol Buffers, "[Language Guide (proto 3)](https://protobuf.dev/programming-guides/proto3/)"
- Matomo, "[Matomo FAQ (faq\_19087)](https://matomo.org/faq/faq_19087/)"
- Vue Router, "[Different History modes](https://router.vuejs.org/guide/essentials/history-mode)"
- Google, "[Best practices to avoid sending Personally Identifiable Information (PII)](https://support.google.com/analytics/answer/6366371?hl=ja)", Analytics Help

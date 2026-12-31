# DD: Displaying popups

## Background

PRD: Displaying popups requires that the website show, to users who match the delivery conditions (R1), one popup that is the one with the newest registration time (R3) among the popups not yet shown (R2), 5 seconds after the page opens (R4), and that the website send display, click, and close actions (R5). It also requires that the website reflect popup registrations and changes in the delivery period within 1 minute (N1), and that pages work as usual even when the delivery server is down (N2).

Of these, R1 and R3 are determined by the popup rows, the path of the opened page, and the current time. In contrast, R2 depends on which popups the user has been shown in the past. Where this history is stored determines whether the SDK or the delivery server decides which popup to show, and that in turn determines how the SDK receives the decision.

The question that this DD answers is who decides which popup to show and with what information, how the decision is passed to the SDK, and how the popup is shown in the page, so that these requirements are met.

## Overview

The SDK and the delivery server show a popup in the following order (Figure 1).

1. The SDK sends page views to the delivery server, batched with the events of up to 1 second, as before.
2. After the delivery server records the events in the request, it decides which popup to show for each page view in the request. From the popups that match the delivery conditions, the delivery server excludes those that the visitor has already been shown, using the table of shown popups (Q1), and selects the one with the newest registration time.
3. The delivery server returns the popup that it decided for each page view in the response to that request (Q2).
4. When 5 seconds have passed since the page view occurred and the user is still on the same page, the SDK shows the popup inside Shadow DOM (Q3).
5. The SDK sends display, click, and close actions as events with the popup ID. The delivery server records them like any other events. When it records an impression event, the delivery server also writes the pair of visitor and popup to the table of shown popups (Q1).

![Figure 1: Configuration for displaying popups](images/dd-display-1.svg)

Figure 1: Configuration for displaying popups. The top row shows the processing that the SDK performs inside a website page, and the bottom row shows the processing of the delivery server. The colored boxes are the processing that the design questions in this DD decide. The parentheses show the design question that decides each process.

Of this configuration, the following three parts involve trade-offs between options and require a decision.

- Checking whether a popup was already shown (Q1, R2): The delivery server keeps the fact of display even after it drops events after 2 months; in exchange, the process that records events also writes to the table of shown popups, only for impression events.
- How the SDK receives the popup to show (Q2, R4, N2): Requests to the delivery server do not increase; in exchange, the response to the request that accepts events also carries popups.
- How the SDK shows the popup in the page (Q3, R1, N2): The website's CSS and the popup's CSS do not affect each other; in exchange, the SDK must reset inherited properties.

## Q1 Checking whether a popup was already shown

To satisfy R2, the delivery server must know, when it decides which popup to show, whether the visitor has been shown that popup before. R2 requires that users not see the same popup even on later visits, so the delivery server must keep the fact of display for the whole delivery period of that popup. The delivery period has no upper limit, so it can be longer than 2 months. The fact of display is recorded as the impression event of R5. However, the delivery server deletes recorded events from PostgreSQL when they are more than 2 months old.

### Chosen design: Store already-shown pairs in a dedicated table

When the delivery server records an impression event, it writes one row to the table of shown popups in the same transaction. The row holds the visitor ID, the popup ID, and the time of display, and the delivery server puts an index on the pair of visitor ID and popup ID. When the delivery server decides which popup to show, it uses this index to search for a row for that pair of visitor and popup. The delivery server keeps the table of shown popups separate from the events table and does not delete its rows. Therefore, the fact of display remains even after the delivery server drops a monthly table.

The check on each page view happens frequently. In contrast, because of R2, writes to the table of shown popups happen at most once per user per popup. Therefore, the frequent check takes a single index lookup, and the cost of writing falls only on recording impression events, which happen rarely. The table of shown popups has as many rows as there are impression events, far fewer than all events.

The delivery server records the events in the request and writes to the table of shown popups before it decides which popup to show. Therefore, when the same request contains an impression event and a page view, the delivery server treats that popup as already shown in the decision for that page view.

With this method, if the same user opens the next page before the impression event is recorded, the delivery server cannot determine that the popup was already shown. Therefore, the SDK also stores the ID of the shown popup in sessionStorage, and does not show the popup with that ID in the same tab. The records on the delivery server handle the check on later visits.

### Rejected alternative: Search recorded impression events with a partial index

Another option is for the delivery server to create a partial index that contains only the impression events among the recorded events ([PostgreSQL](https://www.postgresql.org/docs/current/indexes-partial.html)), and to search it for an impression event for that pair of visitor and popup that occurred at or after the start of the delivery period. The check takes one index lookup, the same as in the chosen design. With this method, the process that records events has no branch that looks at the event name and writes to another table, and the fact of display is kept in only one place, the recorded events.

However, the delivery server drops events more than 2 months old together with their monthly table. For a popup whose delivery period is longer than 2 months, the impression events of the month in which delivery started are deleted in the middle of the delivery period. After that, the delivery server cannot determine that the user was already shown the popup and shows the same popup again, which violates R2.

### Rejected alternative: The SDK stores the history in localStorage

Another option is for the SDK to store the IDs of shown popups in localStorage and to decide by itself whether to show a popup. With this method, the delivery server is not involved in the check.

However, Safari deletes the storage that scripts can write to when the user has not used the site for 7 days ([WebKit](https://webkit.org/blog/10218/full-third-party-cookie-blocking-and-more/)). Therefore, a user who visits again after 8 or more days would see the same popup again, which violates R2.

## Q2 How the SDK receives the popup to show

Because of Q1, the delivery server, which can search the table of shown popups, decides which popup to show. The SDK must receive the delivery server's decision every time a page opens. Because of R4, the SDK shows the popup 5 seconds after the page opens, so the decision only needs to arrive by then. Also, because of N2, the SDK must not block page display or interaction while it waits for the decision.

### Chosen design: Receive the decision in the response to the request that sends page views

The SDK sends page views batched with the events of up to 1 second, as before. The delivery server puts the popup that it decided for each page view in the response to that request. Like the request, the response is binary defined in .proto.

```proto
// The response that the delivery server returns to a request whose events it accepted.
message CollectResponse {
  // One entry for each page view that shows a popup.
  repeated PopupDecision decisions = 1;
}

message PopupDecision {
  // Event ID of the page view for which the popup was decided.
  string page_view_event_id = 1;
  Popup popup = 2;
}

message Popup {
  string popup_id = 1;
  string headline = 2;
  string body = 3;
  // /madeleine/images/<hash> or a URL that starts with https.
  string image_url = 4;
  string button_label = 5;
  string button_url = 6;
  // # followed by 6 hexadecimal digits. Empty if the marketer did not choose a color.
  string button_color = 7;
}
```

The delay before the SDK sends a page view is at most 1 second, so the decision usually arrives before the 5 seconds of R4. The SDK counts 5 seconds from the occurrence time of the page view. If the decision arrives before 5 seconds, the SDK shows the popup when 5 seconds have passed; if it arrives later, the SDK shows the popup when it arrives. In either case, if the user has moved to another page, the SDK discards the decision without showing the popup. With this method, the number of requests that reach the delivery server stays the same as now.

When the delivery server accepts events, it returns 200 and a CollectResponse body, whether or not there are decisions. Page views that do not show a popup are not included in decisions, so if no page view has a decision, the body is 0 bytes. The SDK does not branch on the status code, and always reads a 200 body as a CollectResponse. This is because returning 204 No Content only when there is no decision would split the SDK's handling of success into two cases.

The SDK continues processing the page without waiting for the decision (N2). When the request fails, the SDK does not show a popup on that page. The failed events are resent, and the delivery server returns decisions again for page views that arrive through the resend. If the user has already moved to another page, the SDK discards that decision.

### Rejected alternative: Send a dedicated request every time a page opens

Another option is for the SDK to ask the delivery server, every time a page opens, which popup to show on that page. With this method, the decision arrives without waiting for events to be sent.

However, because of R4 the SDK waits 5 seconds before it shows the popup, so an earlier decision does not make the display earlier. On the other hand, requests to the delivery server increase by the number of page views. Both methods satisfy R4 and N2, so we adopt the chosen design, which does not add frequent requests.

## Q3 How the SDK shows the popup in the page

The SDK renders the popup inside the website's page. The website's CSS can apply to every element in the page. If the website's CSS changes how the popup looks, the popup is not shown as the template defines, and the display does not meet R1. Conversely, if the popup's CSS applies to the website's elements, the page cannot be shown as usual, which violates N2.

### Chosen design: Render inside Shadow DOM

The SDK adds one element at the end of the page, and renders the popup inside the Shadow DOM attached to that element. Selectors outside the Shadow DOM do not match elements inside it, and selectors inside do not match elements outside ([MDN](https://developer.mozilla.org/ja/docs/Web/API/Web_components/Using_shadow_DOM)). However, inherited properties such as font size and color are inherited across the Shadow DOM boundary. Therefore, the SDK resets all properties to their initial values on the popup's top-level element, and then applies the template's styles.

The SDK adds the template's CSS to the Shadow DOM with adoptedStyleSheets, not with a style element. When the website restricts styles with style-src of its Content Security Policy, browsers disable the CSS of style elements that scripts add. This restriction does not apply to CSS added with adoptedStyleSheets.

### Rejected alternative: Add elements directly to the page

Another option is for the SDK to add elements directly to the page and style them with class names that have a unique prefix. With this method, the popup's selectors do not match the website's elements.

However, the website's element-name selectors such as button and img also match the popup's elements. Therefore, on some websites the popup is not shown as the template defines, which violates R1.

### Rejected alternative: Render inside an iframe

Another option is for the SDK to render the popup inside an iframe. The inside of an iframe is a separate document, so the website's CSS, including inherited properties, does not apply to the popup. This method also satisfies R1 and N2.

However, the document outside the iframe does not know the height of the content inside the iframe. Therefore, the SDK would need logic that sends the content height from inside the iframe to the outside by message and resizes the iframe to fit. Shadow DOM separates styles within the same document, so it does not need this logic. Therefore, the SDK uses Shadow DOM.

## Detailed design

### How the delivery server decides which popup to show

The delivery server searches for popups that match the delivery conditions, using the URL path of the page view and the time at which it accepted the request. If the target page's match type is exact match, a popup matches when its path is the same as the page path. If the match type is prefix match, a popup matches when the page path starts with the registered path. The delivery server excludes already-shown popups from the matching popups (Q1), and selects the one with the newest registration time.

The delivery server fetches the popup rows from PostgreSQL every time it decides, and does not keep them in memory. Therefore, when a marketer registers a popup or changes a delivery period, the decision changes from the next page view, which satisfies N1.

### How the SDK renders the popup

The SDK renders the headline, body, image, button, and close button according to the layout of the modal template. The body and the image are optional fields, so the SDK does not render them when they are empty.

The SDK gives the button label white or black, whichever has the higher contrast ratio with the button color. Whatever the button color is, the ratio is at least the 4.5:1 that WCAG 2.2 requires ([W3C](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html)).

The SDK renders the popup following the WAI-ARIA Dialog (Modal) pattern ([W3C](https://www.w3.org/WAI/ARIA/apg/patterns/dialogmodal/)). The SDK gives the popup container the dialog role and aria-modal, and names the container by pointing aria-labelledby at the headline. When the SDK shows the popup, it moves focus into the popup, and when the popup closes, it returns focus to the original element. Users can close the popup with the close button or the Escape key. Either way, the SDK sends popup\_close.

### Interaction events

The SDK sends display, click, and close actions as events named popup\_impression, popup\_click, and popup\_close. Each of these events has the popup ID in the event parameter popup\_id. The SDK does not accept custom events whose names start with popup\_. This is because if the website sent events with the same names, the already-shown check (Q1) would give wrong results.

The SDK sends popup\_impression at the moment it actually renders the popup. If the user leaves the page within 5 seconds and the SDK does not show the popup, the SDK does not send popup\_impression, so the website shows the same popup on the next visit.

The delivery server also counts these three events per popup ID in the in-memory aggregate of the live view (DD: Live view). The live view shows, for each popup, its headline and the number of displays, clicks, and close actions in the last 30 minutes. The delivery server reads the headlines from PostgreSQL each time it displays the live view.

## References

- PostgreSQL "[Partial Indexes](https://www.postgresql.org/docs/current/indexes-partial.html)"
- WebKit "[Full Third-Party Cookie Blocking and More](https://webkit.org/blog/10218/full-third-party-cookie-blocking-and-more/)"
- MDN "[Using shadow DOM](https://developer.mozilla.org/ja/docs/Web/API/Web_components/Using_shadow_DOM)"
- W3C "[Dialog (Modal) Pattern](https://www.w3.org/WAI/ARIA/apg/patterns/dialogmodal/)"
- W3C "[Understanding SC 1.4.3: Contrast (Minimum)](https://www.w3.org/WAI/WCAG22/Understanding/contrast-minimum.html)"

# PRD: Collecting events

## Background

Measuring user behavior is a prerequisite for engagements that match that behavior. To show such an engagement while the user is using the site, the product needs to know the user's sequence of actions while the user is still on the site.

Currently, the GA4 user explorer lets you check the behavior of individual users. However, GA4 can take 24 to 48 hours to process data ([Google](https://support.google.com/analytics/answer/11198161)). For example, suppose a user views a product page, adds the product to the cart, and leaves the site without purchasing. If GA4 processing takes this long, this sequence of actions appears in GA4 only after the user has left the site.

That is, with GA4, the behavior becomes known only after the user leaves the site. Therefore, as long as marketers rely on behavior collected in GA4, they cannot show users who are on the site an engagement that matches their behavior. To solve this problem, the product collects events that occur on the website directly into its own delivery server.

## Approach

The product shows the website's events per user, in the order they occurred, within 5 seconds of occurrence (Figure 1). In the example above, the product shows the user's sequence of actions within 5 seconds after the user adds the product to the cart.

![Figure 1: Comparison of the current state and the state after adoption of the product](images/prd-collection-1.png)

Figure 1: Comparison of the current state and the state after adoption of the product. The upper row shows the current state, and the lower row shows the state after adoption. Currently, behavior data becomes viewable only after GA4 processes it. After adoption, the product shows one user's events in the order they occurred, within 5 seconds of occurrence.

Between occurring in the browser and being shown, an event is collected by the delivery server, recorded, and retained. As the entry point of this flow, the product collects events that occur on the website into the delivery server. To collect events, the product needs to define what it collects as an event and which user each event belongs to.

## New concepts

### Event

The product collects two kinds of events: page views and custom events. A page view is an event that occurs when a user displays a page. A custom event is any event other than a page view, and the website's code sends it with an arbitrary name. Event parameters are additional values attached to an event, such as a product ID or a price. Page view, custom event, and event parameter are terms used in GA4.

### Visitor ID

The product distinguishes which user an event belongs to by the visitor ID. A visitor ID is an ID issued once per browser, and the term is used in KARTE. Events that occur in the same browser carry the same visitor ID. The product treats one visitor ID as one user. If a user deletes stored data such as browser cookies, or uses a different browser, the user receives a new visitor ID and is treated as a different user. In KARTE's SDK for apps as well, a new visitor ID is issued when stored data is lost, for example by reinstalling the app ([KARTE Developers](https://developers.karte.io/docs/karte-for-app-visitor_id-lifecycle)).

### Example

Table 1 shows example events of a user who opens the site in Chrome for the first time. This user's visitor ID is v-7f3a.

| Occurrence time | Event name | Event parameters | URL |
| --- | --- | --- | --- |
| 2026-12-09 10:00:00 | page\_view | None | / |
| 2026-12-09 10:00:42 | page\_view | None | /items/123 |
| 2026-12-09 10:01:15 | add\_to\_cart | item\_id=123, price=2980 | /items/123 |
| 2026-12-09 10:03:50 | page\_view | None | /cart |

The page\_view events in rows 1, 2, and 4 are page views that the product measures just because the website embeds the SDK. The add\_to\_cart event in row 3 is a custom event that the add-to-cart button's handler sends, and it has the product ID and the price as event parameters. If this user opens the site in the same Chrome the next day, those events also carry v-7f3a. If this user opens the site in a different browser, the user receives a new visitor ID.

## Requirements

### Functional requirements

#### R1 The website measures page views automatically.

The website also measures screen transitions in a single-page application (SPA) as page views. Page views show which pages a user viewed and in what order. If developers write code to send a page view on each page, views of pages where they forgot to write that code are not measured, and the user's sequence of events has gaps. In an SPA, a change of screen does not cause a page load. Therefore, if the website measures only page loads, page views for screen transitions are missing.

#### R2 The website sends custom events with arbitrary names, together with event parameters.

Some actions, such as adding to the cart or purchasing, cannot be expressed as page views. In Table 1 as well, only the custom event in row 3 shows that the user added a product to the cart. Event parameters are necessary when the details of an action are used in delivery conditions (for example, users who added a product priced at 10,000 yen or more to the cart). If the website does not include event parameters at collection time, the events collected until then do not retain the details of the actions.

#### R3 The website attaches the same visitor ID, across sessions, to events that occur in the same browser.

A session is a sequence of interactions from when a user starts using the site until 30 minutes pass without interaction. If each session receives a different ID, the product records a product the user viewed yesterday and a product the same user added to the cart today as actions of different users. This identification is a prerequisite for using behavior across sessions in delivery conditions.

### Non-functional requirements

#### N1 The website displays pages and accepts interactions as usual even when the delivery server is down.

The delivery server goes down during updates and failures. If page display or interactions stop while waiting to send events, a delivery server outage becomes a website outage.

#### N2 If the delivery server is down for 10 minutes or less, the website resends the events that occurred during the outage after the server resumes.

If the website does not resend the events from the outage, the product does not record the user's behavior during the outage. The browser retains the events to resend while the user keeps the page open. Because this uses the storage of the user's browser, the retention period has an upper limit. The value of 10 minutes allows for short outages caused by restarts of the delivery server. Because of resending, the same event can reach the delivery server twice.

#### N3 The website also sends events that occur just before the user moves to another page or closes the tab to the delivery server.

As in row 4 of Table 1, the event just before the user leaves the site shows what the user did last. If this event does not arrive, the product records a user who opened the cart page and then left as a user who left right after adding a product to the cart. However, when the browser is force-quit, the browser stops processing even in the middle of sending. Therefore, losing events in this case is unavoidable.

#### N4 Of the query parameters in the URL, the website sends only those that the website's operator decides may be recorded.

URL queries can contain secret values, such as password reset tokens, and personal information, such as email addresses. If the product records such values, people who view the recorded events can read them. Google also asks users to make sure that URL paths and parameters contain no personal information, so that they do not send personal information to Analytics ([Google](https://support.google.com/analytics/answer/6366371?hl=ja)). However, queries also contain values that show user behavior, such as product IDs and advertising campaign names. Which query parameters show behavior and which are secret values differs from website to website. Therefore, the website's operator decides which parameters may be recorded. Note that the product records URL paths as they are. The website's design is responsible for keeping personal information out of paths.

## Out of scope

- Recording events that reach the delivery server without loss, without duplicates, and within 5 seconds of occurrence
- Retaining recorded events with no time limit and viewing them per user in the order they occurred
- Recording session boundaries
- Linking user IDs of logged-in users, and identifying users across multiple browsers

## References

- KARTE Developers, "[When is visitor\_id issued and deleted in KARTE for App?](https://developers.karte.io/docs/karte-for-app-visitor_id-lifecycle)", PLAID, Inc.
- Google, "[\[GA4\] Data freshness](https://support.google.com/analytics/answer/11198161)"
- Google, "[Best practices to avoid sending Personally Identifiable Information (PII)](https://support.google.com/analytics/answer/6366371?hl=ja)", Analytics Help

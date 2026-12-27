# DD: Measuring app events

## Background

PRD: Measuring app events requires the app to send the same events as the website to the delivery server, with a visitor ID per installation and the user ID of the logged-in user (R1 to R4). It also requires the app to resend the events that occurred while it was offline or while the delivery server was down, within 72 hours of their occurrence (N2).

The delivery server's event intake assumes requests from browsers. The delivery server leaves keeping the visitor ID and checking the sender to the browser's cookies and Origin header, and it does not record events more than 11 minutes after their occurrence. In contrast, an app has no browser, and the resends of N2 arrive up to 72 hours after the occurrence.

The question that this DD answers is how, in an app without a browser, the SDK should create and keep visitor IDs and events, and where and how the delivery server should accept them. The delivery server needs to record an event that arrives 72 hours later only once.

## Overview

The app's SDK and the delivery server handle the events of the app in the following order (Figure 1).

1. When the app launches for the first time, the SDK generates a visitor ID and stores it in an area that is not included in the device's backups (Q1, R3).
2. The SDK attaches an event ID, the occurrence time, the screen name, and the user ID to screen views and custom events (R1, R2, R4). For events that occur right after a launch, the SDK attaches the user ID after the app passes it to the start function. The SDK stores each event in a file on the device until it is sent successfully (N2).
3. The SDK batches the events that occur within 1 second and sends them, together with the visitor ID, to the delivery server's path for apps (Q1). The SDK sends the stored events in order of occurrence, oldest first.
4. On the path for apps, the delivery server checks the Content-Type instead of the Origin header, and records the events with the visitor ID in the body (Q1).
5. For events more than 11 minutes after their occurrence, the delivery server detects duplicates by checking not only the event IDs from the last 15 minutes but also the recorded events of the same visitor ID (Q2).
6. The SDK checks the delivery server's response and decides whether to delete or resend the stored events. The SDK deletes events more than 72 hours after their occurrence.

![Figure 1 Architecture for measuring app events](images/dd-app-events-1.svg)

Figure 1: Architecture for measuring app events. The upper row shows the processing that the SDK performs in the app, and the lower row shows the processing of the delivery server. The three highlighted boxes are the parts that change from measuring website events, and the parentheses show the design questions and requirements that determine each box.

Of this architecture, the following two points involve trade-offs between options and require decisions.

- How the app sends the visitor ID (Q1, R3): The delivery server receives the visitor ID from two places, the cookie and the body. In exchange, the SDK stores the visitor ID itself and does not need to imitate the browser's cookies and Origin header.
- Detecting duplicates of events that arrive late (Q2, N2): Each time the delivery server records an event more than 11 minutes after its occurrence, it searches the recorded events once. In exchange, the table of event IDs from the last 15 minutes stays the same size as when the delivery server accepts only websites.

## Q1 How the app sends the visitor ID

By R3, the SDK needs to attach the same visitor ID to the events that occur in the same installation. The website's intake leaves keeping the visitor ID to the browser. The delivery server writes the visitor ID as an HttpOnly cookie with Set-Cookie, and the browser attaches that cookie to the next request. In addition, the delivery server rejects requests whose Origin header is not the website's. An app's HTTP client does not add an Origin header, and where it stores cookies depends on the app's settings.

### Chosen design: The SDK generates the visitor ID and sends it in the body

When the app launches for the first time, the SDK generates a visitor ID in the same format as the ones the delivery server issues (26 characters that represent a 128-bit random number with uppercase letters and the digits 2 to 7), and stores it on the device. The SDK sends the visitor ID in the body of the request. For requests from apps, the delivery server does not read the cookie and does not check the Origin header. The delivery server checks the format of the visitor ID in the body, counts requests per visitor ID, and records the events.

On the website's intake, the delivery server checks the Origin header so that a page on another site cannot make the user's browser send events with the visitor ID in that user's cookie. For requests from apps, the delivery server does not read the cookie. A page on another site cannot know the visitor IDs of other users, so it can send events only with visitor IDs it made up.

The check of the Origin header also prevents a page on another site from making its viewers' browsers send events with visitor IDs it made up. To prevent this on the path for apps, the delivery server accepts only requests whose Content-Type is application/protobuf. Before a browser sends a request with this Content-Type to another origin, it checks with an OPTIONS request whether it may send it ([MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Guides/CORS)). The delivery server does not allow it in this check, so the browser does not send the actual request. The app's SDK can set any Content-Type, so it passes this check.

Therefore, even if the delivery server does not check the Origin header, senders cannot do anything more than before. Sending events with made-up visitor IDs is something that programs other than browsers, which can fake the Origin header, can already do on the website's intake (DD: Protecting event intake).

On the website, the delivery server issues the visitor ID. This is because Safari's ITP keeps cookies longer only when a response from the same IP address as the website wrote them with Set-Cookie (DD: Collecting events). Apps have no such constraint, and only the SDK reads and writes the visitor ID. Therefore, the SDK generates the visitor ID. When the SDK generates it, the SDK can attach a visitor ID to the first event even if the app is offline when it launches for the first time. In addition, the website's SDK waits to send the next events until the first response returns, but the app's SDK can send them without waiting.

### Rejected alternative: The SDK attaches the cookie and the Origin header

Another possible method is for the SDK to set the website's origin in the Origin header, store the visitor ID that the delivery server wrote with Set-Cookie as a cookie, and attach it to the next request. With this method, the delivery server can accept the app's events without changes.

However, by default, iOS URLSession uses a cookie storage that is shared by the whole app ([Apple](https://developer.apple.com/documentation/foundation/urlsessionconfiguration/httpcookiestorage)). If the app deletes all cookies in this storage at logout, the visitor ID changes within the same installation, which violates R3. To avoid this, the SDK needs a cookie storage of its own. That is, with this method too, the SDK stores the visitor ID itself. On top of that, the SDK needs to imitate the browser's Origin header and wait to send the next events until the first response returns.

For these reasons, this DD adopts the chosen design, in which the SDK generates the visitor ID and sends it in the body.

## Q2 Detecting duplicates of events that arrive late

PRD: Recording events requires the delivery server to record the same event as one event (R2). The same event arrives twice when the delivery server recorded it but the response did not reach the SDK, and the SDK resent it with the same event ID. By N2, the app's SDK continues this resending until 72 hours after the occurrence. For example, if the app's connection drops on a subway and the response does not arrive, the SDK resends the same event a few hours later. This resend arrives more than 15 minutes after the first arrival, so the delivery server cannot detect the duplicate with the event IDs from the last 15 minutes.

### Chosen design: Check only events more than 11 minutes after their occurrence against the recorded events as well

The delivery server records events whose corrected occurrence time is later than 72 hours and 1 minute before the reception time. The 1 minute is, as in DD: Recording events, a margin for the error of the clock correction. As before, the delivery server adds the event IDs of all events to the table of the last 15 minutes and records only the events it could add. This table detects two requests that arrive at the same time and the same event arriving again within 15 minutes.

In addition, for events whose corrected occurrence time is earlier than 11 minutes before the reception time, the delivery server searches the recorded events of the same visitor ID for the same event ID. The range that the delivery server searches is the events that occurred from 72 hours and 2 minutes before to 1 minute after the reception time. This range is the range that the delivery server accepts (from 72 hours and 1 minute before to 1 minute after) plus 1 minute of margin. The same event that arrived first is recorded with the same visitor ID. Its occurrence time differs only by the difference between the two clock corrections, so it falls within the range thanks to this margin. The delivery server records only the events for which it did not find the same event ID. This search uses the index of the visitor ID and the occurrence time on the events table, and reads only the events of one visitor ID in 72 hours. In a table of 5 million events in which each visitor ID has 25 events in 72 hours, the delivery server searches for one event in about 0.05 ms.

Amplitude also detects duplicates per device over a long period. When an event with the same insert\_id arrives for the same device\_id within the past 7 days, Amplitude ignores the event that arrived later ([Amplitude](https://amplitude.com/docs/apis/analytics/http-v2)).

The delivery server performs this search only for events that arrive after the app was offline or the delivery server was down. The website's SDK stops resending 10 minutes after the occurrence, so the website's events do not go through this search. That is, the delivery server records the majority of events, which arrive without delay, as before, and puts the cost of the search only on the minority of events that arrive late.

### Rejected alternative: Extend the table of the last 15 minutes to 72 hours

If the delivery server kept 72 hours of event IDs in the table of the last 15 minutes, it could detect all duplicates with one unique constraint and would not need to search the recorded events.

However, this table would be 288 times the size of the 15-minute table (72 hours ÷ 15 minutes). At the peak of 1,000 events per second that PRD: Recording events estimates, this table would hold about 260 million event IDs. DD: Recording events rejected detecting duplicates with all event IDs because, once the index of event IDs, which are random values, no longer fits in memory, every recording causes disk reads. This DD rejects the 72-hour table for the same reason. Although the events that arrive late are a minority, this method keeps even the event IDs of the events that arrive without delay for 72 hours.

For these reasons, this DD adopts the chosen design, in which only events more than 11 minutes after their occurrence are also checked against the recorded events.

## Detailed design

### Storing the visitor ID

The SDK stores the visitor ID in a file that is not included in the device's backups. On iOS, the SDK sets isExcludedFromBackup on a file in Application Support. On Android, the SDK stores it in the directory of getNoBackupFilesDir().

R3 requires that the app gets a new visitor ID when it is installed again. Values stored in the iOS Keychain remain on the device even after the app is deleted ([Apple Developer Forums](https://developer.apple.com/forums/thread/36442)). Therefore, if the SDK stored the visitor ID in the Keychain, the reinstalled app would keep using the previous visitor ID. In addition, iOS UserDefaults is copied to the new iPhone when data is transferred to it ([Apple Developer Forums](https://developer.apple.com/forums/thread/778806)). Android Auto Backup also restores the app's data, except getNoBackupFilesDir() and some other directories, when the app is installed again or on a new device ([Android Developers](https://developer.android.com/identity/data/autobackup)). If the visitor ID were restored to a new device while the old device is still in use, the two devices would send events with the same visitor ID.

On iOS, isExcludedFromBackup only tells the system which files it can exclude. Apple states that the value is not a mechanism to guarantee that the files never appear in a backup or on a restored device ([Apple](https://developer.apple.com/documentation/foundation/optimizing-your-app-s-data-for-icloud-backup)). Apple's documentation also does not confirm whether the files are excluded when data is transferred directly from device to device to a new iPhone ([Apple Developer Forums](https://developer.apple.com/forums/thread/853078)). Therefore, on iOS, the visitor ID can still move to a new iPhone. Even so, among the places where the SDK can store a value on iOS, this file is the only one that does not keep the value after a reinstall and that the SDK can ask the system to leave out of backups and transfers, so the SDK uses it. Some file operations reset the value, so the SDK sets it on the directory at every launch ([Apple](https://developer.apple.com/documentation/foundation/optimizing-your-app-s-data-for-icloud-backup)).

If the visitor ID moves to a new iPhone, the person who transferred the data uses both devices. Therefore, the delivery server counts the same person's two devices as one visitor until the old device stops sending events, and the events of other people never mix in. On Android, Auto Backup always excludes the directory of getNoBackupFilesDir(), and device-to-device transfer also excludes it by default ([Android Developers](https://developer.android.com/identity/data/autobackup)).

### Attaching the user ID

Each time the app launches, it calls the SDK's start function and passes the user ID if the user is logged in, or an empty value if not. The app also passes the user ID when the user logs in, and clears the user ID when the user logs out. The SDK keeps the user ID only in memory and attaches the user ID at that time to each event it creates (R4). This is the same as the method in which the website passes the user ID to init each time a page loads (DD: Linking user IDs). If the login expires while the app is not running, the app passes an empty value at the next launch, so the delivery server learns of the logout from the events without a user ID.

The app can call the start function after it reads the login state from the device asynchronously. Therefore, the screen view that the SDK measures automatically when the first screen appears can occur before the start function. If the SDK sent this screen view without a user ID, the delivery server would determine that a logged-in user logs out every time the user launches the app. Therefore, the SDK holds the events that occur before the start function is called, and stores them after it attaches the user ID that it received in the start function.

### Detecting screen views

On iOS, the SDK replaces viewDidAppear(\_:) of UIViewController with method swizzling so that the SDK is called each time a screen appears. Each time, the SDK follows the UIViewController of the screen in front. The SDK follows the presented modal, the top of a UINavigationController, and the selected screen of a UITabBarController, in this order. If that instance differs from the previous screen, the SDK measures a screen view whose screen name is its class name. The SDK compares instances rather than class names so that it also measures screens of the same class in a row, such as moving from a product detail screen to the detail screen of another product. Firebase also measures screen views automatically by the class name of the UIViewController in front, and uses method swizzling on iOS ([Firebase](https://firebase.google.com/docs/analytics/screenviews)). Method swizzling can conflict with other libraries that replace the same method, so the app can turn off the automatic measurement in the settings.

On Android, the SDK receives the fact that an Activity came to the front with Application.registerActivityLifecycleCallbacks. An Activity also comes to the front when the app returns from the background and when a dialog that requests a permission closes. The screen has not changed in these cases, so, as on iOS, the SDK measures a screen view whose screen name is the class name of the Activity only when the instance of the Activity that came to the front differs from the previous screen.

In SwiftUI apps and in apps that switch screens within one Activity, the class of the screen does not change, so the SDK cannot detect screen changes. Firebase also tells SwiftUI apps to set screen names manually ([Firebase](https://firebase.google.com/docs/analytics/screenviews)). These apps send screen views by passing the screen name to a function of the SDK (R1).

The SDK sends a screen view as an event named screen\_view. The SDK attaches, to every event and not only to screen views, the screen name of the screen in front when the event occurred. This is because the PRD makes the app's custom events the same as the website's (R2), and the website's events have the URL of the page where they occurred. App screens have no URL, so the SDK leaves the URL of the event empty and puts the screen name in a separate field.

### Storing and sending

As soon as the SDK creates an event, it appends the event to a file in the same area as the visitor ID. The SDK deletes from the file the events that it sent successfully, the events that received a response indicating that resending would not be accepted either (such as 400), and the events more than 72 hours after their occurrence. When there is no response, or when the SDK receives a response indicating that the request temporarily cannot be accepted (408, 429, 5xx), the SDK resends with increasing intervals. The SDK also resends when the app launches and when the device connects to the network.

The SDK sends the stored events in order of occurrence, oldest first, and sends the next request after it receives the response to the previous one. The delivery server divides the user ID periods by comparing events with the latest period in order of occurrence (DD: Linking user IDs). If events do not arrive in order of occurrence, the delivery server divides the periods wrongly. For example, suppose a user who was logged in as u-1001 logs out while offline and causes event e2, and then logs in again and causes event e3. If e3 arrives before e2, the delivery server records e3 in the period of u-1001. When e2 arrives after that, the delivery server ends the period of u-1001 at e2 and starts a period without a login. As a result, e3, which it already recorded, falls into the period without a login. Because the SDK sends the oldest events first, one request at a time, events arrive in order of occurrence even after the app was offline. The body of one request is 64 KiB or less, which the delivery server accepts.

The SDK sends on a thread other than the one that handles the app's screens, and returns control to the app's code immediately. Therefore, even when the delivery server returns no response, the display and operations of the app's screens do not stop (N1).

When the app moves to the background, the SDK sends the stored events without waiting for the 1-second batch (N3). On iOS, the app is suspended about 5 seconds after it moves to the background ([Apple](https://developer.apple.com/documentation/uikit/extending-your-app-s-background-execution-time)). Therefore, the SDK extends the execution time with beginBackgroundTask(withName:expirationHandler:) before it sends. On Android, the SDK receives the fact that the app moved to the background with ProcessLifecycleOwner and sends. Even if the OS stops the app during sending, the events remain in the file, and the SDK sends them at the next launch.

### Path for apps

If the delivery server handled requests differently depending on whether the body has a visitor ID, it could accept the app's events on the same path as the website. Even so, the delivery server separates a path for apps (for example, example.com/madeleine/app/) under /madeleine/ on the same host as the website. If it accepted them on the same path, the delivery server would read even the body of a request whose Origin header is not the website's, and reject it only after checking whether it has a visitor ID. In addition, the delivery server would change whether it adds Set-Cookie depending on the body. With separate paths, the delivery server can decide how to handle the cookie and the Origin header from the path alone, before it reads the body. The path for apps is under /madeleine/, so the forwarding settings of the website's load balancer do not change.

### Checking requests

On the path for apps too, the delivery server limits the body size, the number of requests per visitor ID, and the number of requests processed concurrently across the whole intake, as on the website's intake (DD: Protecting event intake). If the format of the visitor ID in the body is not correct, the delivery server returns 400. The visitor IDs that the SDK generates are always in the correct format, so only senders other than a genuine SDK receive 400. Even if the SDK's requests exceed the per-visitor-ID limit (300 per minute) while resending after the app was offline, the SDK receives 429 and resends, so the events are recorded.

### Event format

The app's SDK sends the same CollectRequest as the website's SDK, and puts the visitor ID and the screen name of each event in new fields. The website's SDK sends these fields empty, and the delivery server uses the visitor ID in the cookie. The delivery server records the screen name in a new column of the events table.

```proto
message CollectRequest {
  int64 sent_at_ms = 1;
  repeated Event events = 2;
  string visitor_id = 3;  // Visitor ID that the app's SDK generated
}

message Event {
  // The fields from event_id to user_id (1 to 6) do not change
  string screen_name = 7;  // Screen name when the event occurred (apps only)
}
```

## Out of scope

- Extending the time until the website's SDK stops resending (10 minutes after the occurrence)

## References

- [Apple: httpCookieStorage](https://developer.apple.com/documentation/foundation/urlsessionconfiguration/httpcookiestorage)
- [Apple: Extending your app’s background execution time](https://developer.apple.com/documentation/uikit/extending-your-app-s-background-execution-time)
- [Apple Developer Forums: iOS autodelete Keychain items after uninstall?](https://developer.apple.com/forums/thread/36442)
- [Apple Developer Forums: NSUserDefaults + iPhone Transfer Issues](https://developer.apple.com/forums/thread/778806)
- [Apple: Optimizing Your App’s Data for iCloud Backup](https://developer.apple.com/documentation/foundation/optimizing-your-app-s-data-for-icloud-backup)
- [Apple Developer Forums: Direct Quick Start migration while excluding app records from iCloud Backup](https://developer.apple.com/forums/thread/853078)
- [Android Developers: Back up user data with Auto Backup](https://developer.android.com/identity/data/autobackup)
- [Firebase: Measure screenviews](https://firebase.google.com/docs/analytics/screenviews)
- [Amplitude: HTTP V2 API](https://amplitude.com/docs/apis/analytics/http-v2)

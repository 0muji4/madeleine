# DD: Showing popups in apps

## Background

PRD: Showing popups in apps requires the delivery server to accept, for each popup, the registration of the platforms to show it on and the places to show it on each platform (R1). The app shows popups, with the same template content and rules as the website, to users who match the delivery conditions (R2), and sends their actions as events (R3). In addition, the PRD requires the app to show a popup within 1 second after the user meets its behavior conditions (N1), and to switch the display within 1 minute after a registration or a delivery period changes (N2).

On the website, the delivery server decides which popup to show, triggered by the recorded events, and returns it to the SDK in the response to the request that delivered the events (DD: Displaying popups). The delivery server determines the place by the path of the page where the triggering event occurred, and determines whether a popup was already shown from the table of shown popups. The app's events also reach the same delivery server and carry the screen name of the screen where they occurred and the user ID (DD: Measuring app events). Therefore, if the delivery server replaces the value it uses to determine the place, from the path to the screen name, it can decide the app's popups in the same way as the website's. In contrast, app screens have no Shadow DOM, so how the SDK draws a popup needs to be decided anew.

The question that this DD answers is how the app's SDK should draw popups, and how the delivery server should handle registrations per platform.

## Overview

The marketer, the delivery server, and the app's SDK handle popups in the following order (Figure 1).

1. For each popup, the marketer selects the platforms to show it on and registers the place to show it on each platform. The place is the page path on the website, and the screen name of each app in the iOS app and the Android app (R1).
2. The SDK includes its platform in the requests that send events.
3. As on the website, the delivery server decides which popup to show, triggered by the recorded events. The delivery server takes as candidates only the popups for which the platform of the request is selected, and compares the screen name of the triggering event with the screen name for that platform (R2).
4. The delivery server returns the popup it decided in the response to the request that delivered the events.
5. If the screen where the triggering event occurred is still in front, the SDK draws the popup with the OS's components (Q1).
6. The SDK sends display, click, and close actions as events with the popup ID (R3).

![Figure 1 Architecture for showing popups in apps](images/dd-app-popups-1.svg)

Figure 1: Architecture for showing popups in apps. The upper row shows the processing of the delivery server, and the lower row shows the processing that the SDK performs in the app. The highlighted box is the processing that the design question in this DD decides, and the parentheses show the design question and requirements that determine each process.

Of this architecture, the following point involves a trade-off between options and requires a decision.

- How to draw popups (Q1, R2, N1): The code that draws the template exists in three places, the website, iOS, and Android. In exchange, the app does not need to create a WebView at every launch.

## Q1 How to draw popups

By R2, the app shows popups with the same template fields as the website (headline, body, image, button, and close button). By N1, the app shows a popup within 1 second after the user meets its behavior conditions. App screens are built with the OS's UI components, so the SDK needs to choose between drawing the popup with the OS's UI components and placing a WebView in the app and drawing it with HTML.

### Chosen design: Draw with the OS's UI components

The SDK draws a modal that arranges the five fields of the template, with UIKit on iOS and with Views on Android, and lays it over the screen in front. The template has only five fields, so the code with which the SDK draws it on each OS is small. Firebase In-App Messaging also draws templates such as Modal with the SDK's code, and apps can change or replace that code ([Firebase](https://firebase.google.com/docs/in-app-messaging/customize-messages)).

With this method, the code that draws the same template exists once in each of the website, iOS, and Android SDKs. Therefore, changing the look of the template requires changing the three SDKs together.

### Rejected alternative: Draw with a WebView

Another possible method is for the SDK to place a WebView in the app and draw the popup with the same HTML and CSS as the website's SDK. With this method, the code that draws the template is a single one shared with the website. KARTE shows in-app messages in a WebView, and on iOS creates the WebView when the SDK is initialized and keeps it in memory ([KARTE Developers](https://developers.karte.io/docs/appendix-iam-spec-ios-sdk-v2)).

However, a WebView takes time to create. On iOS, creating a WKWebView can delay the app's startup by 100 milliseconds or more ([Apple Developer Forums](https://developer.apple.com/forums/thread/733774)). On Android too, the startup processing of a WebView is heavy and by default runs on the UI thread ([Android Developers](https://developer.android.com/develop/ui/views/layout/webapps/optimize-webview-startup)). If the SDK created the WebView when it shows a popup, the time to create it would be added to the 1 second of N1. To avoid this, the SDK would need to create the WebView at every launch, as KARTE does, and every launch, including those of users who never see a popup, would pay this time. A popup is shown to the same user only once, so showing one is rare. This method would put a cost on launches, which happen frequently, for the sake of rare displays.

For these reasons, this DD adopts the chosen design, in which the SDK draws with the OS's UI components.

## Detailed design

### Registering the places to show popups

For each popup, the delivery server stores which of the website, the iOS app, and the Android app to show it on, and the place to show it on each selected platform (R1). The place on the website is, as before, the path and the match type (exact match or prefix match). The places in the iOS app and the Android app are their screen names. Screen names have no hierarchy like paths, so the delivery server compares screen names by exact match. The delivery server accepts only registrations that select one or more platforms and enter a place for each selected platform.

The iOS app and the Android app have separate screen name fields because the same screen can have different screen names in the two apps. The screen names that the SDK measures automatically are class names (DD: Measuring app events), so, for example, the screen name of the home screen is HomeViewController on iOS and HomeActivity on Android.

### Passing the platform

The app's SDK puts its platform in a new field of CollectRequest. The website's SDK sends this field empty, and the delivery server treats requests with an empty platform as requests from the website. On the path for apps, the delivery server accepts only requests whose platform is iOS or Android.

```proto
enum Platform {
  PLATFORM_UNSPECIFIED = 0;  // The website's SDK does not send a platform
  PLATFORM_IOS = 1;
  PLATFORM_ANDROID = 2;
}

message CollectRequest {
  // The fields from sent_at_ms to visitor_id (1 to 3) do not change
  Platform platform = 4;
}
```

### How the delivery server decides which popup to show

As with page views on the website, the delivery server decides the popups without behavior conditions, triggered by the app's screen views. The delivery server decides the popups with behavior conditions, triggered by the events used in behavior conditions (DD: In-session delivery conditions). The delivery server takes as candidates only the popups for which the platform of the request is selected and whose screen name for that platform is the same as the screen name of the triggering event. The rest of the procedure is the same as on the website. The delivery server excludes the popups already shown, using the table of shown popups, and selects the one with the newest registration time. The already-shown check applies to the rows of shown popups in all periods of a logged-in user (DD: Linking user IDs), so a popup that was shown on the website is not shown in the app (R2).

Popups triggered by a screen view are shown 5 seconds after the screen appears, as with page views on the website. The delivery server reads the popup rows from PostgreSQL each time it decides, so a registration or a change in the delivery period takes effect from the next trigger (N2).

### The screen to show a popup on

The SDK keeps the instance of the screen where each event occurred in memory, linked to the event ID. When the SDK receives a decision in a response, it starts loading the image at once. When the wait time has passed and the image has loaded, the SDK checks whether the screen where the triggering event occurred is still in front. If it is, the SDK draws the popup. If the user has moved to another screen, the SDK discards the popup. Loading the image takes up to a few seconds, and the user can move to another screen in the meantime, so the SDK checks right before drawing. When an event resent after the app was offline is the trigger, the screen where that event occurred is no longer in front either, so the SDK does not show the popup.

On a screen where the SDK has shown a popup, the SDK discards the popups that arrive later (R2). If a popup with behavior conditions arrives while the SDK is waiting 5 seconds after a screen view, the SDK shows the latter immediately and cancels the display after 5 seconds, as on the website.

### Drawing

The SDK arranges the headline, body, image, button, and close button in a modal. The body and the image are optional fields, so the SDK does not draw them when they are empty. The URL of an image uploaded to the delivery server is a path that starts with /madeleine/images/. The SDK loads the image by joining this path to the host of the delivery server.

On iOS, the SDK sets accessibilityViewIsModal on the outer view of the modal so that VoiceOver reads only the inside of the popup. On Android, the SDK shows the modal in a Dialog so that the back operation also closes the popup. When the user presses the button, the SDK passes the button's URL to the OS to open it. This URL can be the URL of a web page or a custom URL scheme that opens a screen of the app.

### Interaction events

The SDK sends display, click, and close actions as popup\_impression, popup\_click, and popup\_close, the same as the website, and puts the popup ID in the event parameter popup\_id (R3). The SDK sends popup\_impression when it actually draws the popup. The SDK does not accept custom events whose names start with popup\_. This is because if the app sent events with the same names, the delivery server would determine wrongly whether a popup was already shown.

The SDK follows the same steps for users in the control group. The SDK loads the image, checks whether the screen where the triggering event occurred is still in front, and sends popup\_holdout instead of drawing the popup (DD: Control groups). This way, users of the two groups are counted under the same conditions, up to whether the popup could be drawn. If the SDK sent popup\_holdout when it received the decision, users who left the screen while the image loaded would drop out of the shown group only. Users who leave a screen right away are less likely to convert, so the conversion rate of the shown group would come out higher. In exchange, the devices of users in the control group also download images that are never shown.

### Display within 1 second

The time from the occurrence of the event that meets the conditions to the display consists of the round trip to the delivery server, loading the image, and drawing. The round trip includes the recording and evaluation by the delivery server, which are the same processing as for the website (DD: In-session delivery conditions).

Table 1 shows the time from meeting the behavior conditions to the display, measured 20 times each with and without an image on a Pixel 8a (Android 17) connected over Wi-Fi 5 to a delivery server on the same LAN. The popup with an image used a 194,306-byte image.

| Part | Without an image (median / maximum) | With an image (median / maximum) |
| --- | --- | --- |
| Round trip to the delivery server | 77 ms / 99 ms | 81 ms / 95 ms |
| Loading the image | None | 70 ms / 100 ms |
| Drawing | 31 ms / 42 ms | 43 ms / 66 ms |
| Total | 109 ms / 137 ms | 193 ms / 226 ms |

Table 1: Time from meeting the behavior conditions to the display, measured 20 times each with and without an image on a Pixel 8a (Android 17) over Wi-Fi 5 with a delivery server on the same LAN. Drawing is the time from the end of both the round trip and the image loading to the first frame of the popup.

Even with an image, the maximum total is 226 ms, which leaves about 770 ms before 1 second. With a delivery server on the internet, the round trip and the image loading each add the latency of the path from the device to the delivery server, and the remaining 770 ms is available for that latency. The round trip and the image loading depend on the network and the delivery server rather than on the OS, so the same values apply to iOS. Drawing depends on the OS, and Table 1 includes only drawing on Android. Even if drawing on iOS took 660 ms, 10 times the maximum of 66 ms on Android, the total would be 226 − 66 + 660 = 820 ms, within 1 second.

## Out of scope

- Matching the look of popups pixel for pixel between the website and the app

## References

- [Firebase: Customize your Firebase In-App Messaging messages](https://firebase.google.com/docs/in-app-messaging/customize-messages)
- [KARTE Developers: How in-app messages are displayed (iOS)](https://developers.karte.io/docs/appendix-iam-spec-ios-sdk-v2)
- [Apple Developer Forums: How can I prevent WKWebView initialization from hurting app startup time so much?](https://developer.apple.com/forums/thread/733774)
- [Android Developers: Optimize WebView startup](https://developer.android.com/develop/ui/views/layout/webapps/optimize-webview-startup)

# Madeleine SDKs

The SDKs measure events on your website and in your apps, send them to the delivery server, and show popups. How to add each SDK is in its directory:

- [Website](web/README.md)
- [iOS](ios/README.md)
- [Android](android/README.md)

Each SDK sends events to the delivery server under the origin of your website. The engineers who run the delivery server [forward these requests to it](../docs/running-the-delivery-server.md#forwarding-the-requests-of-the-sdks).

## Rules common to the SDKs

- Event names that start with `popup_` are reserved for the popups that the SDK shows.
- The delivery server uses the user ID without verifying it. Use an ID that is hard to guess, not an email address or a sequential number.
- While a suppression started with `startPopupSuppression` continues, the SDK discards the popups that arrive and sends neither `popup_impression` nor `popup_holdout`. The SDK suppresses popups until every identifier passed to `startPopupSuppression` is passed to `endPopupSuppression`, so include the name of the component in the identifier. On a website, a suppression ends when the page is reloaded. In an app, it ends when the app exits.

The names and the values of user properties follow [these rules](../docs/setting-user-properties.md).

## Rules common to the iOS and Android SDKs

Pass the origin of your website to `configure`. The app's SDK sends events to `/madeleine/app/v1/events` under it. Call `start` at every launch, after the app knows whether a user is logged in, because the SDK holds the events until then.

- The SDK measures a screen view each time another screen comes to the front, with the class name of the screen as the screen name.
- The SDK generates a visitor ID at the first launch and stores it in a directory excluded from backups. Reinstalling the app gives it a new visitor ID.
- The SDK keeps the events that it could not send for up to 72 hours, and sends them when the device connects to a network, when the app launches and when the app moves to the background.
- To show a popup in an app, check the app on the operator pages and enter the screen name. The SDK draws the popup over the screen where the triggering event occurred, if that screen is still in front. A button URL that is a path opens that page of the website, and a custom URL scheme opens a screen of the app.

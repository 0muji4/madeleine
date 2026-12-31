# Madeleine SDK for iOS

Before adding the SDK, read [the rules common to the SDKs](../README.md#rules-common-to-the-sdks) and [the rules common to the iOS and Android SDKs](../README.md#rules-common-to-the-ios-and-android-sdks).

The iOS SDK is the Swift package `Madeleine` at the root of this repository, for iOS 15 or later. In Xcode, add the package by the URL of this repository.

```swift
import Madeleine

// In application(_:didFinishLaunchingWithOptions:), before the first screen appears.
Madeleine.configure(serverURL: URL(string: "https://www.example.com")!)
Madeleine.start(userID: currentUser?.id)

// Measure a custom event. The SDK attaches the name of the screen in front.
Madeleine.track("add_to_cart", params: ["item_id": "A-1001", "price": 2980])

// When the user logs in or out.
Madeleine.setUserID(nil)

// When the app learns or changes an attribute of the user, set it as a user property. Pass nil to clear it.
Madeleine.setUserProperty("plan", "free")
Madeleine.setUserProperty("registered_at", .time(Date()))

// Suppress popups while a payment sheet is open.
Madeleine.startPopupSuppression("checkout_sheet")
Madeleine.endPopupSuppression("checkout_sheet")
```

The screens are UIViewControllers, and the SDK learns that one has come to the front by replacing `viewDidAppear(_:)` of UIViewController. In SwiftUI apps, or if another library also replaces that method, pass `measuresScreenViews: false` to `configure` and call `Madeleine.trackScreenView("Home")` when a screen appears.

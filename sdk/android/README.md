# Madeleine SDK for Android

Before adding the SDK, read [the rules common to the SDKs](../README.md#rules-common-to-the-sdks) and [the rules common to the iOS and Android SDKs](../README.md#rules-common-to-the-ios-and-android-sdks).

The Android SDK is the library module `sdk/android/madeleine`, for Android 7.0 (API level 24) or later. It is not published to Maven Central yet, so include the module in your app's Gradle build:

```kotlin
// settings.gradle.kts
include(":madeleine")
project(":madeleine").projectDir = file("../madeleine/sdk/android/madeleine")

// build.gradle.kts of your app module
dependencies {
    implementation(project(":madeleine"))
}
```

The module applies the `com.android.library` plugin without a version, so declare it in the root `build.gradle.kts` with the version of the Android Gradle plugin that your app uses, for example `id("com.android.library") version "9.5.3" apply false`.

```kotlin
import madeleine.Madeleine

// In Application.onCreate, before the first Activity appears.
Madeleine.configure(this, "https://www.example.com")
Madeleine.start(currentUser?.id)

// Measure a custom event. The SDK attaches the name of the screen in front.
Madeleine.track("add_to_cart", mapOf("item_id" to "A-1001", "price" to 2980))

// When the user logs in or out.
Madeleine.setUserId(null)

// When the app learns or changes an attribute of the user, set it as a user property. Pass null to clear it.
Madeleine.setUserProperty("plan", "free")
Madeleine.setUserProperty("registered_at", Date())

// Suppress popups while a payment sheet is open.
Madeleine.startPopupSuppression("checkout_sheet")
Madeleine.endPopupSuppression("checkout_sheet")
```

The screens are Activities. In apps that switch screens within one Activity, pass `measuresScreenViews = false` to `configure` and call `Madeleine.trackScreenView("Home")` when a screen appears. The back operation closes a popup.

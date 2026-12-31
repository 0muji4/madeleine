# Madeleine SDK for websites

Before adding the SDK, read [the rules common to the SDKs](../README.md#rules-common-to-the-sdks).

The SDK is the npm package `@madeleine/web`. It is not published to the npm registry yet. Run `npm pack` in `sdk/web` to build `madeleine-web-0.0.0.tgz`, and `npm install` that file in your website's project.

```ts
import {
  endPopupSuppression,
  init,
  setUserId,
  setUserProperty,
  startPopupSuppression,
  track,
} from '@madeleine/web';

// Call init once each time a page loads. On pages where a member is logged in, pass the member's user ID.
init({userId: currentMember?.id, queryParams: ['utm_source']});

// Measure a custom event. Use it as a behavior condition by its name.
track('add_to_cart', {item_id: 'A-1001', price: 2980});

// When the website learns or changes an attribute of the user, set it as a user property. Pass null to clear it.
setUserProperty('plan', 'free');
setUserProperty('registered_at', new Date());

// When the member logs out without a page load, remove the user ID.
setUserId();

// Suppress popups while a payment sheet is open.
startPopupSuppression('checkout_sheet');
endPopupSuppression('checkout_sheet');
```

- The SDK sends events to `/madeleine/v1/events` and loads uploaded popup images from `/madeleine/images/`, both on the website's own origin.
- The SDK removes the query from URLs before it sends them, except for the parameters listed in `queryParams`.
- A popup image can also be a URL starting with `https` on your media host. If your website restricts images with a Content Security Policy, add that host to `img-src`. Uploaded images come from the website's own origin, so `'self'` covers them.

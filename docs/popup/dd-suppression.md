# DD: Suppressing popup display

## Background

PRD: Suppressing popup display requires two things. One is that the website and the app can start and end display suppression at any time (R1). The other is that, while suppressing, the website and the app do not show popups and record neither displays nor holdouts (R2). On the website, display suppression ends when another page loads.

The website and app SDKs show the popup of a decision that arrives from the delivery server after the wait time in the decision passes. When another decision arrives on the same page while the SDK waits to show a popup, the SDK replaces the waiting popup with the popup of that decision. Since the SDK makes the final decision on whether to show a popup in this way, display suppression can be implemented within the SDK alone. The delivery server and delivery conditions do not change.

To implement display suppression in the SDK, two things need to be decided. One is how the SDK combines suppression when several components on the same page each start and end it. The other is whether the SDK ends suppression when the screen changes in a single-page application on the website.

## Overview

The SDK handles display suppression in the following order.

1. The components of the website and the app start display suppression by passing an identifier, and end suppression by passing the same identifier. The SDK keeps the identifiers it is suppressing for as a set (Q1).
2. While the set of identifiers is not empty, the SDK does not show popups that arrive from the delivery server, and sends neither popup_impression nor popup_holdout. The SDK discards a popup that is waiting to be shown when suppression starts.
3. On the website, the set of identifiers remains until the page is reloaded. Even when the screen changes in a single-page application, the SDK does not empty the set (Q2). In the app, the set of identifiers remains until the app exits.

In this architecture, the decisions with a trade-off between options are the following two.

- Q1: Representing suppression with a single on/off value is the simplest. However, when one component ends suppression, the suppression started by another component also ends. With a set of identifiers, the same happens when two components use the same identifier. However, the overlap of identifiers can be prevented by how each component names its identifier.
- Q2: If the SDK ends suppression each time the screen changes, popups are shown on the next screen even if a developer forgets to write the code that ends suppression. However, depending on the order in which the SDK detects the change, the SDK clears the suppression that the tie-up screen's component started.

## Q1 Handling suppression from several components

By R1, the website and the app start and end display suppression at any time. The two situations in the background of the PRD can happen on the same page at the same time. The code of the website and the app is divided into components for each page or screen and shared components called from several pages. For example, the component of a tie-up page starts suppression when the page opens. The shared component of the payment sheet starts suppression when the sheet opens, and ends suppression when the sheet closes. R2 requires that popups are not shown while either situation continues. However, the two components do not call each other, and do not know whether the other uses suppression. Also, the code that opens the sheet can be called twice without the code that closes it in between.

### Chosen: a set of identifiers

A component starts suppression by passing an identifier, and ends suppression by passing the same identifier. The SDK keeps the identifiers it is suppressing for as a set, and suppresses display while the set is not empty. In the example above, even when the payment sheet's shared component closes the sheet and ends suppression, the identifier of the tie-up page's component remains in the set. Therefore, the SDK continues to suppress. Even if the code that opens the sheet is called twice and starts suppression twice with the same identifier, the set holds that identifier only once. Therefore, when the code that closes the sheet ends suppression once, the SDK deletes that identifier from the set.

With this method too, when two components use the same identifier, one ending suppression also ends the other's suppression. This overlap can be prevented within each component by how it names its identifier, such as including the component name. However many identifiers there are, the SDK decides just by checking whether the set is empty right before showing a popup.

### Rejected: a single on/off value

Firebase In-App Messaging keeps whether to suppress display as a single boolean ([Firebase](https://firebase.google.com/docs/reference/swift/firebaseinappmessaging/api/reference/Classes/InAppMessaging)). This method is the simplest. However, when the payment sheet's shared component turns suppression off when the sheet closes, the suppression started by the tie-up page's component also ends. As a result, company B's popup is shown on company A's page, so this method violates R2. To prevent this, developers would need to know across the whole site which situations can happen at the same time, and check the other situations before a component turns suppression off. The more situations there are, the harder this check becomes.

### Rejected: counting starts and ends

The SDK keeps the number of times suppression started minus the number of times it ended, and suppresses display while the value is positive. With this method too, one component never ends another component's suppression. However, if the code that opens the sheet is called twice and the code that closes it is called only once, the value stays at 1. Then suppression never ends, and no popup is shown until the page is reloaded on the website, or until the app exits in the app.

### Rejected: returning a function that ends the suppression each time it starts

Each time suppression starts, the SDK returns a function that ends that suppression. The component calls that function when it ends suppression. With this method, identifiers never overlap. However, if the code that opens the sheet is called twice, the component keeps only the function returned the second time, and loses the function returned the first time. The suppression started the first time can no longer be ended, so suppression never ends, as with counting. The overlap of identifiers can be prevented by how each component names its identifier. In contrast, to prevent losing a function, developers would need to prevent every case in which the code is called more than once.

## Q2 Screen changes in a single-page application

By R1, on the website, display suppression ends when another page loads. In a single-page application, the screen changes without reloading the page. The website SDK detects these changes from changes in the history, and measures them as page views. Developers write components that start suppression when entering a tie-up screen, and end suppression when leaving the tie-up screen.

### Chosen: continue suppression until the page is reloaded

The SDK does not empty the set of identifiers even when the screen changes. The SDK deletes an identifier from the set only when a component ends suppression by passing that identifier. When the page is reloaded, the browser discards the page's memory, so the set also disappears. If a developer forgets to write the code that ends suppression when leaving a tie-up screen, popups are not shown in that tab until the page is reloaded. Even in this case, a competitor's popup is not shown. Developers can check the remaining identifiers with the mechanism described in the detailed design, and find the cause.

### Rejected: ending suppression each time the screen changes

The SDK empties the set of identifiers each time it measures a page view. With this method, popups are shown on the next screen even if a developer forgets to write the code that ends suppression. However, the order between when the SDK detects the change in the history and when the next screen's component starts suppression depends on how the site's router works. If the tie-up screen's component starts suppression first and the SDK detects the change afterward, the SDK clears that suppression. Then company B's popup is shown on the tie-up screen, so this method violates R2. The failure that this method causes is exactly what the background of the PRD aims to prevent.

## Detailed design

### Popups waiting to be shown

The SDK discards a popup that is waiting for the wait time or for its image to load when suppression starts. The SDK also discards the popups of decisions that arrive during suppression. A discarded popup does not become shown, so the delivery server makes it a candidate again on the next page or screen. Even after suppression ends, the SDK does not show the discarded popups.

### Recording holdouts

The SDK treats popups for the control group in the same way as popups it shows, up to right before showing them. At the moment of showing, the SDK sends popup_holdout instead of showing the popup. During suppression, the SDK does not send popup_holdout at this moment either. Therefore, in situations where display is suppressed, neither users in the shown group nor users in the control group are recorded.

### How long suppression lasts

The website SDK keeps the set of identifiers only in the page's memory, and does not save it in browser storage. Therefore, when the page is reloaded, the browser discards the page's memory, so the set also disappears. When the browser restores the page from the bfcache, the same page continues, so the set remains as it is. The app SDK keeps the set of identifiers in the app's memory, so the set also disappears when the app exits. When a component starts suppression before the SDK starts, the SDK also adds that identifier to the same set.

### Checking the identifiers being suppressed for

When the SDK discards a popup during suppression, it writes the identifiers in the set at that moment to the developer log: the browser console for the website SDK, and each OS's developer log for the app SDKs. Developers can identify why popups are not shown from the remaining identifiers.

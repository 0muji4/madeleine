# PRD: Suppressing popup display

## Background

Popups must not be shown on pages or in situations where they should not appear. For example, at the request of the advertiser company A, a recipe site creates tie-up recipe pages that use company A's products. The marketer registers a popup that promotes company B's products for pages whose path starts with /recipes/. If company B's popup is shown on company A's tie-up page, the site damages its contract and trust with company A. However, delivery conditions decide the target by the page path, so the marketer cannot tell tie-up pages apart by their paths. Even if the marketer could exclude tie-up pages one by one from the target pages, the marketer would need to update the settings of company B's popup each time a tie-up page is added. If the marketer forgets to update them even once, company B's popup is shown on company A's page. The state within the same page can also make a situation where popups should not be shown. For example, if a popup is shown while the user has a payment sheet open over the home screen, the payment is interrupted. The marketer cannot express this state with delivery conditions. In both situations, it is the website and the app, which build the pages and screens, that know for certain that popups should not be shown. In Firebase In-App Messaging, the app can suppress message display so as not to interrupt a sequence of payment screens ([Firebase](https://firebase.google.com/docs/in-app-messaging/modify-message-behavior)). To solve this problem, the product lets the website and the app suppress popup display.

## Approach

While suppressing display, the website and the app do not show popups that arrive from the delivery server. Delivery conditions and the process in which the delivery server chooses popups do not change. On a tie-up page, the website starts suppressing display when the page opens (Figure 1). The marketer does not need to exclude tie-up pages from the target pages of popups.

![Figure 1 Comparison of display on a tie-up page currently and with suppression](images/prd-suppression-1.svg)

Figure 1: Comparison of display on a tie-up page currently and with suppression. A user opens company A's tie-up page, and company B's popup matches the delivery conditions. A filled circle means that the popup is shown, and a dashed circle means that it is not. The band is the period during which display is suppressed. Currently, the website shows company B's popup 5 seconds after the page opens. With suppression, the website starts suppressing when the page opens, so company B's popup is not shown.

## New concepts

### Display suppression

Display suppression is a state in which the website and the app do not show popups, from when they start it until they end it. Display suppression applies to all popups in the same way. Therefore, engineers can build display suppression into the website and the app for situations where popups should not be shown, without knowing which popups the marketer has registered.

## Requirements

### Functional requirements

#### R1 The website and the app can start and end display suppression at any time.

The website and the app can start display suppression even before they start the SDK. Therefore, on a tie-up page, popups are not shown from the moment the page opens. On the website, display suppression lasts only within that page, and ends when another page loads. This is so that popups are shown on the next page even if an engineer forgets to write the code that ends suppression when leaving a tie-up page. In the app, display suppression lasts until the app ends suppression or the app exits.

Table 1 shows when display suppression starts and ends in the two situations in the background.

| Situation | Suppression starts | Suppression ends |
| --- | --- | --- |
| Company A's tie-up page | When the page opens | When another page loads (the website ends it automatically) |
| Payment sheet over the home screen | When the sheet opens | When the sheet closes |

#### R2 While suppressing display, the website and the app do not show popups, and record neither displays nor holdouts.

The website and the app also do not show a popup that is waiting to be shown when suppression starts. A popup that was not shown does not become shown, so it becomes a candidate again on the next page or screen. Even after display suppression ends, the website and the app do not show afterward the popups that arrived during suppression. When suppression ends, the user has often moved away from the action that the popup was for. The website and the app do not record popup_holdout for users in the control group either. In situations where display is suppressed, neither the treatment group nor the control group is recorded, so the two groups are under the same conditions in the comparison of effects. Events such as page views and adding to the cart are measured as before while display is suppressed.

Table 2 shows an example of a user who opens a payment sheet over the home screen.

| Time | Event | Popup |
| --- | --- | --- |
| 10:00:00 | The user opens the home screen | The delivery server chooses the year-end sale popup, and the app waits 5 seconds to show it |
| 10:00:03 | The user opens the payment sheet, and the app starts suppressing display | The popup that was waiting is not shown |
| 10:00:40 | The user closes the sheet, and the app ends display suppression | Not shown (popups that arrived during suppression are not shown afterward) |
| 10:01:10 | The user opens another screen | The year-end sale popup becomes a candidate again |

## Out of scope

- Suppressing only specific popups (using page attributes in delivery conditions)
- Showing, after display suppression ends, the popups that arrived during suppression

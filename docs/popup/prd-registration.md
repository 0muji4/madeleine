# PRD: Registering popups

## Background

In web engagement, the display method that users are least likely to overlook is a popup shown over the page. For this reason, many web engagement tools adopt popups ([IT Select](https://www.itmedia.co.jp/itselect/web-customer-service/)). For example, KARTE can show popups on a website ([ITreview](https://www.itreview.jp/products/karte/profile)), and Sprocket shows popups in response to specific behaviors such as viewing, clicking, and scrolling ([EC no Mikata](https://ecnomikata.com/original_news/35002/)). The effect of a popup depends on which popup is shown to whom. A marketer wants to show a coupon for a product when a user who put the product in the cart the previous day without buying it visits again. Currently, the way for a marketer to show a popup without waiting for a website release is Google Tag Manager (GTM). However, the behaviors that GTM's built-in triggers can use as conditions are behaviors within the page currently shown ([Google](https://support.google.com/tagmanager/answer/7679410?hl=ja)). To use the previous day's behavior as a condition, someone must write JavaScript that records the behavior and keeps it in a cookie in a Custom HTML tag ([Portent](https://portent.com/blog/analytics/how-to-implement-cookie-exceptions-and-triggers-in-gtm.htm)). That is, each time the marketer decides where to show a popup based on past behavior, engineering work is required. Therefore, marketers cannot try a behavior-based popup when they come up with one. To solve this problem, we introduce a path in which the delivery server decides which popup to show based on the behavior it has recorded, and the SDK shows that popup on the website. As the first stage of this path, we enable marketers to register popups on the delivery server.

## Approach

We build this path with the popup as the engagement and with the simplest delivery conditions: the target page and the delivery period (Figure 1). What marketers can do with these delivery conditions, they can also do with GTM. We still build this path first so that we can confirm that the path works before we add delivery conditions that use behavior on top of it. The marketer enters values into a template that defines the popup's fields and their layout, attaches delivery conditions, and registers the popup on the delivery server. Before registering it, the marketer can check the popup with the entered values in a preview.

![Figure 1: Comparison of the current state and the state after the popup delivery path is built](images/prd-registration-1.png)

Figure 1: Comparison of the current state and the state after the popup delivery path is built. The top row shows the current state, and the bottom row shows the state after the path is built. Currently, a GTM tag decides whether to show a popup based on information about the page currently shown. After the path is built, the delivery server, which records each user's behavior, decides which popup to show, and the SDK shows it.

## New concepts

### Popup

A popup is an engagement that is shown over the page and covers part of the page until the user closes it. While the popup is shown, the user cannot interact with the covered part. Therefore, the user either presses the button to move to the page that the popup guides to, or closes the popup and returns to the page.

## Requirements

### Functional requirements

#### R1 The delivery server registers the values that a marketer enters in each field of a template as one popup.

If marketers ask engineers for work every time they put out a popup, the display sometimes cannot keep up with the start or cancellation of a sale. Therefore, this product provides in advance a modal template that is shown over the center of the screen. This template defines the fields headline, body, image, button label, button URL, and button color and their layout, and always has a close button. Because marketers can create a popup just by entering values into each field of the template, they can create and edit popups without asking engineers.

Of these fields, the headline and the button (label and URL) are required, and the body, the image, and the button color are optional. The user reads the headline to understand what the message is about, and uses the button to move to the destination. For a short message, the headline and the button convey it even without the body and the image.

The template sets the button color. Marketers can change it to suit the colors of the page. The template gives the label a color that users can read.

#### R2 The delivery server accepts registration of one set of delivery conditions per popup.

One set of delivery conditions consists of a target page and a delivery period. The marketer specifies the target page with a URL path and how the path matches (exact match or prefix match). When each popup has only one set of delivery conditions, the marketer can tell on which pages and when the popup is shown just by looking at what was registered. To stop a popup partway through, the marketer moves the end time of the delivery period earlier.

Table 1 shows an example of a popup that a marketer registered.

| Setting | Value |
| --- | --- |
| Headline | Year-end sale now on |
| Body | 10% off everything. Until December 31. |
| Image | sale.png |
| Button label | Go to the sale |
| Button URL | /sale |
| Button color | Navy (#1f3a93) |
| Target page | Pages whose path starts with /items/ (prefix match) |
| Delivery period | 2026-12-20 00:00 to 2026-12-31 23:59 |

#### R3 The operator pages show the popup with the values that a marketer entered as a preview, before the marketer registers it.

Once its delivery period starts, a registered popup is shown to the users who open the target pages. If the marketer first sees how the popup looks after the delivery starts, users see a wrong link or image, or a layout broken by long text, before the marketer does. Even if the marketer then stops the delivery, the wrong content cannot be taken back from the users who already saw it.

Therefore, on the pages for registering and changing a popup, the marketer can see the popup with the entered values as a preview. The preview arranges the headline, body, image, and button in the layout of the template, and shows them at both the width on a computer and the width on a smartphone. This is because the same text wraps at different places and has a different height depending on the width. When the marketer presses the button in the preview, the destination page opens. In the example in Table 1, the marketer can press the button "Go to the sale" and check that the sale page opens, before registering the popup.

## Out of scope

- Delivery conditions that use behavior
- Popups built by writing arbitrary HTML and CSS
- Templates other than the modal type (an image-only type, a type with two buttons, a type with input fields, and so on)
- Showing a popup on the actual page to check it before its delivery period. The preview is enough to find mistakes in the content and the destination

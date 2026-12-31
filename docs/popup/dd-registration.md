# DD: Registering popups

## Background

PRD: Registering popups requires that the delivery server register the values that a marketer entered in each field of the template as a popup (R1), that it accept registration of one set of delivery conditions per popup (R2), and that the operator pages show the popup with the entered values as a preview before it is registered (R3).

Of the template fields, the headline, body, button label, button URL, and button color are short strings, and the delivery conditions are also strings and date-times. The delivery server only needs to store these in PostgreSQL as a popup row. In contrast, an image is a file, and the browser loads the image from somewhere when it shows the popup. Therefore, who places the image where, and up to what size the delivery server accepts it, change what the organization must provide and the amount of data that the delivery server transfers.

The preview is shown on the operator pages, but the popup that users see is drawn by the SDK on a page of the website. If the preview looks different from what users see, marketers do not notice a broken layout even when they look at the preview.

This DD answers two questions. One is how the delivery server should accept the image that the marketer specifies, where it should store the image, and up to what size it should accept the image, so that marketers can create popups without asking engineers (R1). The other is how the operator pages should draw the preview, so that it looks the same as the popup that users see (R3).

## Overview

The marketer and the delivery server register a popup in the following order (Figure 1).

1. The marketer opens the page for registering popups on the operator pages, and enters the values of each template field and the delivery conditions.
2. The marketer specifies the image either by uploading a file or by entering a URL that starts with https (Q1).
3. The delivery server checks the format, width, and byte size of the uploaded image, and does not accept images that exceed the limits (Q2).
4. The delivery server stores the accepted image in PostgreSQL, keyed by the hash of its content. The popup row refers to the image by this hash or by the entered URL (Q1).
5. The delivery server serves the image at /madeleine/images/\<hash> on the same origin as the website (Q1).
6. Each time the marketer enters a value, the registration page shows the popup with the values entered so far in the preview (Q3). The marketer checks how it looks and where its button leads, and then registers it.

![Figure 1: Configuration for registering popups](images/dd-registration-1.svg)

Figure 1: Configuration for registering popups. The center shows the delivery server, and the right shows PostgreSQL. The colored boxes are where images are stored and how they are served, which Q1 decides. The parentheses show the design question that decides each process.

Of this configuration, the following three parts involve trade-offs between options and require a decision.

- Where to store images (Q1, R1): The organization only needs to provide PostgreSQL, as before; in exchange, the delivery server handles the transfer of uploaded images.
- Image size (Q2, R1): The delivery server does not need image conversion; in exchange, marketers shrink images that exceed the limits before they upload them.
- How to draw the preview (Q3, R3): The same code draws the preview and the actual popup; in exchange, the delivery server contains part of the code of the SDK.

## Q1 Where to store images

To satisfy R1, marketers must be able to specify images without asking engineers. This product is open-source software that each organization runs on its own servers, so the environment for handling images differs by organization. In organizations that already have a media host, marketers place images there and enter the URLs into tools such as ad delivery tools. On the other hand, some organizations do not have a media host.

### Chosen design: Store uploaded images in PostgreSQL and also accept URLs

The delivery server stores images that marketers upload in a PostgreSQL bytea column, keyed by the SHA-256 of their content. The popup row refers to the image by this hash. The PostgreSQL wiki also recommends bytea for its simplicity when you put files such as images in the database ([PostgreSQL](https://wiki.postgresql.org/wiki/BinaryFilesInDB)).

The delivery server serves images at /madeleine/images/\<hash> with Cache-Control: public, max-age=31536000, immutable. Because the URL contains the hash of the content, the URL changes when the image content changes. Therefore, the browser never needs to reload the image at the same URL, and it does not load the same image twice. For the same reason, the delivery server can also keep an image in memory once it has read the image from PostgreSQL, and serve it from memory from then on.

Storing images in PostgreSQL has little impact on storage or backups. The number of images depends on the number of popups that marketers register, and does not grow with the number of users or events. Even if marketers register 500 popups a year and each image is 200KB, the limit that Q2 decides, the images stored in a year total 100MB. In contrast, the events recorded in the same PostgreSQL grow by about 10.7 GB a day (30 million events × 355 bytes), because one event takes about 355 bytes.

The delivery server also accepts URLs that refer to images on a media host. In organizations that have a media host, marketers do not need to upload the same image to the delivery server again, and image transfers do not pass through the delivery server. However, the delivery server accepts only URLs that start with https. This is because the browser treats an HTTP image that an HTTPS page loads as mixed content ([MDN](https://developer.mozilla.org/ja/docs/Web/Security/Mixed_content)).

In organizations that use images specified by URL, if the website restricts image sources with a Content Security Policy, an engineer adds the media host's domain to img-src once. This work is not needed for each popup, so it does not violate R1. Uploaded images are loaded from the same origin, so 'self' in img-src is enough.

Because popups refer to images by hash, moving image storage to object storage later requires changes only inside the delivery server. The delivery server can either change the image URLs that it returns, or return a redirect to the new location for requests to /madeleine/images/\<hash>.

### Rejected alternative: Place uploaded images in object storage

Another option is to place images in object storage such as Amazon S3 and have the browser load them from there. Even among open-source software that people run on their own servers, Mastodon can place uploaded files in S3-compatible object storage ([Mastodon](https://docs.joinmastodon.org/admin/optional/object-storage/)). With this method, image transfers do not pass through the delivery server.

However, with this method, the organization must provide object storage in addition to PostgreSQL. On the other hand, the amount of data that the delivery server transfers to serve images is small. Even if all of 1 million daily users each showed a popup with a 200KB image once a day, the transfer would be 200GB a day. This is about 2.3MB/s (about 19Mbps) on average, and even if three times the average arrives at peak, it is about 56Mbps. Making object storage mandatory would gain the organization only the removal of this transfer from the delivery server. Therefore, the delivery server puts uploaded images in PostgreSQL.

### Rejected alternative: Place uploaded images on the delivery server's disk

Another option is for the delivery server to place uploaded images as files on its own disk. By default, Mastodon uses this method to place uploaded files on the server ([Akamai](https://www.akamai.com/cloud/guides/linode-object-storage-with-mastodon/)).

However, if the delivery server runs in a container, the images disappear when the container is replaced. The images of registered popups then stop showing, which violates R1. Avoiding this requires a volume that remains when the container is replaced, which adds to what the organization must provide.

## Q2 Image size

The template limits the popup width to 480 CSS pixels and shows the image at that width. High-resolution screens draw 1 CSS pixel with 2 or more device pixels, so the difference in images up to 960 pixels wide is visible on screen. Sending a larger image does not change the image quality that users see, and only increases the transfer. Therefore, the delivery server needs to avoid storing images wider than 960 pixels. However, R1 requires that the delivery server register the values that the marketer entered as they are.

### Chosen design: Do not accept images that exceed the limits

The delivery server accepts only images that are JPEG, PNG, WebP, or GIF, 960 pixels wide or less, and 200KB or less. For an image that exceeds a limit, the delivery server rejects the registration and shows the limit. The marketer shrinks the image and uploads it again. Marketers can shrink images themselves with image editing software and similar tools, so they can still create popups without asking engineers with this method (R1).

200KB is the value that keeps the image transfer estimated in Q1 to about 56Mbps even at peak. Whether a 960-pixel-wide photo fits within this limit will be confirmed during implementation.

### Rejected alternative: The delivery server shrinks and stores images

Another option is for the delivery server to shrink images that exceed the limit to 960 pixels wide and store them again. With this method, marketers can upload large images as they are.

However, if the delivery server decodes and re-encodes an image, users see an image that differs from the one the marketer entered, which violates R1. Re-encoding changes the image quality and sometimes changes the format. Go's standard library can encode JPEG, PNG, and GIF, but has no way to encode WebP ([Go](https://pkg.go.dev/golang.org/x/image/webp)), so WebP images would change to another format. Also, animated GIFs require resizing every frame. If marketers shrink images themselves, they can check the image that will be shown before they register it.

## Q3 How to draw the preview

To satisfy R3, the preview must look the same as the popup that the SDK shows on the website. How a popup looks depends on the width of the screen, as well as on the HTML and CSS that the SDK creates. This is because the CSS of the template makes a popup as wide as the smaller of 90% of the screen width and 480 CSS pixels. R3 requires the preview at both the width on a computer and the width on a smartphone.

### Chosen design: Draw it with the code of the SDK in an iframe

The registration page shows a page for the preview in an iframe, and sends it the values entered so far. The preview page draws the popup with the received values, using the code with which the SDK draws popups. The HTML and CSS of a popup are written in only one place, the SDK. Therefore, when the template changes, the look of the preview changes in the same way.

Browsers treat the width of an iframe as the screen width of the page inside it. Therefore, when an iframe is as wide as the screen of a smartphone, the CSS of the SDK works as it is, and the popup has its width on a smartphone. For the same reason, WordPress shows the content of its template editor in an iframe ([WordPress](https://make.wordpress.org/core/2021/06/29/blocks-in-an-iframed-template-editor/)). Payload CMS runs the frontend of the website in an iframe, and sends it unsaved changes by message to show a preview ([Payload](https://payloadcms.com/docs/live-preview/overview)).

In exchange, the delivery server, written in Go, must contain part of the code of the SDK, written in TypeScript. The detailed design describes how it does so.

### Rejected alternative: The delivery server draws it with HTML and CSS

Another option is for the delivery server to generate, from the entered values, HTML with the same structure as the one that the SDK creates, and to apply the same CSS as the SDK. With this method, the delivery server does not need to contain the code of the SDK.

However, with this method, the HTML and CSS of a popup are written in two places, the SDK and the delivery server. Every change to the template must change both. If a change misses one of them, the preview looks different from the actual popup, which violates R3. In addition, marketers must send a request to the delivery server to update the preview each time they change an entered value.

### Rejected alternative: Draw it directly in the registration page with the code of the SDK

Another option is for the registration page to draw the popup in itself with the code of the SDK, without an iframe. With this method, the HTML and CSS are also in one place, and no code sends values to an iframe.

However, browsers decide the width of the popup from the width of the screen on which the marketer opens the registration page. Therefore, a marketer who opens the registration page on a computer cannot see the preview at the width on a smartphone, which violates R3. Showing that width would need widths for the preview in addition to the CSS of the SDK.

## Detailed design

### Registration pages and list page

The delivery server adds the pages for registering and changing popups and the list page to the operator pages.

The pages for registering and changing popups are forms that the script of the operator pages draws (DD: Operator pages). When an entered value is invalid, the delivery server does not register the popup, and returns the field with the invalid value and the reason. The script keeps the values and the image that the marketer entered, and shows the reason below that field.

The list page sorts popups by registration time, newest first. This lets marketers check the popup that they just registered at the top of the list.

### Preview

The pages for registering and changing popups have one iframe to the right of the inputs, and the marketer switches between the look on a computer and the look on a smartphone. For the look on a computer, the iframe is 640 CSS pixels wide, and the popup in it is 480 CSS pixels wide. For the look on a smartphone, the iframe is 390 CSS pixels wide, and the popup in it is 351 CSS pixels wide. The preview stays on the screen while the marketer scrolls the inputs.

Each time the marketer enters a value, the script of the registration page sends the values entered so far to the iframe with postMessage, and the preview page draws the popup again. For a chosen image, the script sends a URL that refers to the file in the browser, so the delivery server does not store an image for the preview. The page for changing a popup shows the preview of the registered values from when it is opened.

Of the code of the SDK, the preview page uses only the part that creates the elements and the CSS of a popup, and not the part that opens the popup and sends events. When the SDK opens a popup, it moves the focus into the popup. If the preview moved the focus in the same way, the marketer would have to go back to the input after every character.

The button in the preview opens the destination in a new tab, so that the values being entered are not lost. The operator pages and the website have different origins, so when the button URL is a path that starts with /, the preview page adds the origin of the website. When the entered button URL is one that the delivery server does not register, the button has no link.

The script of the registration page is part of the same script as the other operator pages (DD: Operator pages). The script of the preview page is written in TypeScript and bundled with the code of the SDK into one JavaScript file. The bundled file is in the repository, and the delivery server embeds it in its binary. Therefore, engineers who build the delivery server do not need to build the SDK. CI bundles the file again and checks that it is the same as the file in the repository.

### Popup row

The delivery server stores one popup as the following values.

| Value | Content |
| --- | --- |
| ID | A UUID that the delivery server assigns at registration |
| Headline, body, button label | Strings that the marketer entered. The headline and the button label are required, and the body is optional |
| Image | Either the hash of an uploaded image or a URL that starts with https. Optional |
| Button URL | A path that starts with / or a URL that starts with https. Required |
| Button color | # followed by 6 hexadecimal digits. Optional |
| Target page | A URL path, and whether it is an exact match or a prefix match |
| Delivery period | Start time and end time |
| Registration time | The time of registration. Does not change when the popup is updated |

The registration time does not change on update so that, when the delivery server selects the newest popup among the popups that match the same page, the popup that the marketer registered later counts as newer.

The delivery server accepts as a button URL only a path that starts with / and does not start with //, or a URL that starts with https. This is because accepting a URL that starts with javascript: would run an arbitrary script in the browser of the user who presses the button.

### Time zone of the delivery period

The delivery server interprets the date-times of the delivery period that the marketer enters, like the viewing pages do, as date-times in the time zone specified by TZ, and stores them in UTC.

## References

- PostgreSQL wiki "[BinaryFilesInDB](https://wiki.postgresql.org/wiki/BinaryFilesInDB)"
- MDN "[Mixed content](https://developer.mozilla.org/ja/docs/Web/Security/Mixed_content)"
- Mastodon "[Configuring object storage](https://docs.joinmastodon.org/admin/optional/object-storage/)"
- Akamai "[How to Use Linode Object Storage with Mastodon](https://www.akamai.com/cloud/guides/linode-object-storage-with-mastodon/)"
- Go "[golang.org/x/image/webp](https://pkg.go.dev/golang.org/x/image/webp)"
- WordPress "[Blocks in an iframed (template) editor](https://make.wordpress.org/core/2021/06/29/blocks-in-an-iframed-template-editor/)"
- Payload "[Live Preview](https://payloadcms.com/docs/live-preview/overview)"

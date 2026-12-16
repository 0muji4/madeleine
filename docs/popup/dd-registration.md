# DD: Registering popups

## Background

PRD: Registering popups requires that the delivery server register the values that a marketer entered in each field of the template as a popup (R1), and that it accept registration of one set of delivery conditions per popup (R2).

Of the template fields, the headline, body, button label, and button URL are short strings, and the delivery conditions are also strings and date-times. The delivery server only needs to store these in PostgreSQL as a popup row. In contrast, an image is a file, and the browser loads the image from somewhere when it shows the popup. Therefore, who places the image where, and up to what size the delivery server accepts it, change what the organization must provide and the amount of data that the delivery server transfers.

The question that this DD answers is how the delivery server should accept the image that the marketer specifies, where it should store the image, and up to what size it should accept the image, so that marketers can create popups without asking engineers (R1).

## Overview

The marketer and the delivery server register a popup in the following order (Figure 1).

1. The marketer opens the operator pages and enters the values of each template field and the delivery conditions.
2. The marketer specifies the image either by uploading a file or by entering a URL that starts with https (Q1).
3. The delivery server checks the format, width, and byte size of the uploaded image, and does not accept images that exceed the limits (Q2).
4. The delivery server stores the accepted image in PostgreSQL, keyed by the hash of its content. The popup row refers to the image by this hash or by the entered URL (Q1).
5. The delivery server serves the image at /madeleine/images/\<hash> on the same origin as the website (Q1).

![Figure 1: Configuration for registering popups](images/dd-registration-1.svg)

Figure 1: Configuration for registering popups. The center shows the delivery server, and the right shows PostgreSQL. The colored boxes are where images are stored and how they are served, which Q1 decides. The parentheses show the design question that decides each process.

Of this configuration, the following two parts involve trade-offs between options and require a decision.

- Where to store images (Q1, R1): The organization only needs to provide PostgreSQL, as before; in exchange, the delivery server handles the transfer of uploaded images.
- Image size (Q2, R1): The delivery server does not need image conversion; in exchange, marketers shrink images that exceed the limits before they upload them.

## Q1 Where to store images

To satisfy R1, marketers must be able to specify images without asking engineers. This product is open-source software that each organization runs on its own servers, so the environment for handling images differs by organization. In organizations that already have a media host, marketers place images there and enter the URLs into tools such as ad delivery tools. On the other hand, some organizations do not have a media host.

### Chosen design: Store uploaded images in PostgreSQL and also accept URLs

The delivery server stores images that marketers upload in a PostgreSQL bytea column, keyed by the SHA-256 of their content. The popup row refers to the image by this hash. The PostgreSQL wiki also recommends bytea for its simplicity when you put files such as images in the database ([PostgreSQL](https://wiki.postgresql.org/wiki/BinaryFilesInDB)).

The delivery server serves images at /madeleine/images/\<hash> with Cache-Control: public, max-age=31536000, immutable. Because the URL contains the hash of the content, the URL changes when the image content changes. Therefore, the browser never needs to reload the image at the same URL, and it does not load the same image twice. For the same reason, the delivery server can also keep an image in memory once it has read the image from PostgreSQL, and serve it from memory from then on.

Storing images in PostgreSQL has little impact on storage or backups. The number of images depends on the number of popups that marketers register, and does not grow with the number of users or events. Even if marketers register 500 popups a year and each image is 200KB, the limit that Q2 decides, the images stored in a year total 100MB. In contrast, the events recorded in the same PostgreSQL grow by about 9GB a day (30 million events × 300 bytes), assuming 300 bytes per event.

The delivery server also accepts URLs that refer to images on a media host. In organizations that have a media host, marketers do not need to upload the same image to the delivery server again, and image transfers do not pass through the delivery server. However, the delivery server accepts only URLs that start with https. This is because the browser treats an HTTP image that an HTTPS page loads as mixed content ([MDN](https://developer.mozilla.org/ja/docs/Web/Security/Mixed_content)).

In organizations that use images specified by URL, if the website restricts image sources with a Content Security Policy, an engineer adds the media host's domain to img-src once. This work is not needed for each popup, so it does not violate R1. Uploaded images are loaded from the same origin, so 'self' in img-src is enough.

Because popups refer to images by hash, moving image storage to object storage later requires changes only inside the delivery server. The delivery server can either change the image URLs that it returns, or return a redirect to the new location for requests to /madeleine/images/\<hash>.

### Rejected alternative: Place uploaded images in object storage

Another option is to place images in object storage such as Amazon S3 and have the browser load them from there. Even among open-source software that people run on their own servers, Mastodon can place uploaded files in S3-compatible object storage ([Mastodon](https://docs.joinmastodon.org/admin/optional/object-storage/)). With this method, image transfers do not pass through the delivery server.

However, with this method, the organization must provide object storage in addition to PostgreSQL. On the other hand, the amount of data that the delivery server transfers to serve images is small. Even if all of 1 million daily users each showed a popup with a 200KB image once a day, the transfer would be 200GB a day. This is about 2.3MB/s (about 19Mbps) on average, and even if three times the average arrives at peak, it is about 56Mbps. Making object storage mandatory would gain the organization only the removal of this transfer from the delivery server. Therefore, the delivery server puts uploaded images in PostgreSQL.

### Rejected alternative: Place uploaded images on the delivery server's disk

Another option is for the delivery server to place uploaded images as files on its own disk. By default, Mastodon uses this method to place uploaded files on the server ([Akamai](https://www.akamai.com/cloud/guides/linode-object-storage-with-mastodon/)).

However, if the delivery server runs in a container, the images disappear when the container is replaced. Also, if the delivery server runs on multiple machines, one machine cannot serve an image that was uploaded to another machine. In both cases, the images of registered popups stop showing, which violates R1. Avoiding this requires a shared volume, which adds to what the organization must provide.

## Q2 Image size

The template limits the popup width to 480 CSS pixels and shows the image at that width. High-resolution screens draw 1 CSS pixel with 2 or more device pixels, so the difference in images up to 960 pixels wide is visible on screen. Sending a larger image does not change the image quality that users see, and only increases the transfer. Therefore, the delivery server needs to avoid storing images wider than 960 pixels. However, R1 requires that the delivery server register the values that the marketer entered as they are.

### Chosen design: Do not accept images that exceed the limits

The delivery server accepts only images that are JPEG, PNG, WebP, or GIF, 960 pixels wide or less, and 200KB or less. For an image that exceeds a limit, the delivery server rejects the registration and shows the limit. The marketer shrinks the image and uploads it again. Marketers can shrink images themselves with image editing software and similar tools, so they can still create popups without asking engineers with this method (R1).

200KB is the value that keeps the image transfer estimated in Q1 to about 56Mbps even at peak. Whether a 960-pixel-wide photo fits within this limit will be confirmed during implementation.

### Rejected alternative: The delivery server shrinks and stores images

Another option is for the delivery server to shrink images that exceed the limit to 960 pixels wide and store them again. With this method, marketers can upload large images as they are.

However, if the delivery server decodes and re-encodes an image, users see an image that differs from the one the marketer entered, which violates R1. Re-encoding changes the image quality and sometimes changes the format. Go's standard library can encode JPEG, PNG, and GIF, but has no way to encode WebP ([Go](https://pkg.go.dev/golang.org/x/image/webp)), so WebP images would change to another format. Also, animated GIFs require resizing every frame. If marketers shrink images themselves, they can check the image that will be shown before they register it.

## Detailed design

### Operator pages

The delivery server places the popup registration pages, like the viewing pages, on the server that listens on a loopback address. The marketer opens these pages through port forwarding to the delivery server's host.

The list page sorts popups by registration time, newest first. This lets marketers check the popup that they just registered at the top of the list.

The delivery server accepts only the registration and update requests whose Origin header matches the origin of the operator pages. This prevents another site opened in the marketer's browser from sending a form to the loopback address and rewriting popups. Checking the Host header prevents DNS rebinding, but it does not prevent such form submissions.

### Popup row

The delivery server stores one popup as the following values.

| Value | Content |
| --- | --- |
| ID | A UUID that the delivery server assigns at registration |
| Headline, body, button label | Strings that the marketer entered. The headline and the button label are required, and the body is optional |
| Image | Either the hash of an uploaded image or a URL that starts with https. Optional |
| Button URL | A path that starts with / or a URL that starts with https. Required |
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

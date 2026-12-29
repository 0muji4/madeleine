# PRD: Delivery conditions on country

## Background

Some campaigns and services announced in popups can be used only in certain countries. For example, the marketer wants to show a coupon for products shipped only within Japan, or a sweepstakes that follows Japanese law, only to users in Japan. If the popup is shown to users in other countries, they are offered a benefit they cannot use. Firebase Remote Config also has the country found from the IP address of the request as a condition for targeting ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). However, the delivery conditions of this product currently have no country. The language condition is available, but the language and the country do not always agree. Some users live in Japan and use their devices in English, and others live abroad and use Japanese. JavaScript in the browser has no means to know the country from the IP address, so to know the country on the website, an engineer needs to find it on the server and pass it to the page. To solve this problem, the product adds the country to the delivery conditions.

## Approach

The delivery server receives the IP address of the request each time it accepts events from the website and the app. Therefore, the delivery server finds the country from the IP address of the request. The marketer only adds conditions on the country to the audience of a popup, and can target popups by country without changing the website or the app (Table 1, Table 2).

## New concepts

### Country

The country is the country of the place where the user is using the website or the app at that time, and the delivery server finds it from the IP address of the request. It is not the country where the user lives or the user's nationality. Therefore, when a user who lives in Japan uses the service while traveling abroad, the country is the destination of the trip. The country is expressed as a two-letter country code of ISO 3166-1, such as JP or US.

The country found from the IP address can differ from the actual country. MaxMind estimates the accuracy of the country in its data at 99.8% ([MaxMind](https://support.maxmind.com/hc/en-us/articles/4407630607131)). In addition, the country of a user who uses a VPN is the country where the VPN server is.

## Requirements

### Functional requirements

#### R1 The delivery server accepts the registration of conditions on the country in the audience.

The marketer registers a list of countries and either "is one of" or "is none of". With "is none of", the marketer does not have to list every country other than Japan to show a guide for overseas users to users outside Japan. Firebase Remote Config also specifies countries as a list of two-letter country codes of ISO 3166-1 ([Firebase](https://firebase.google.com/docs/remote-config/condition-reference)). The country of a user whose country could not be found is "no value". A list can also hold "no value". "Is none of" with a list that holds only JP also matches users whose country could not be found, so to exclude users who may or may not be in Japan as well, the marketer also puts "no value" in the list. A popup without a condition on the country matches users in all countries.

Table 1 shows an example of registering a popup that announces a coupon for products shipped only within Japan. The template fields are omitted.

| Setting | Value |
| --- | --- |
| Target page | Pages whose path starts with /items/ (prefix match) |
| Delivery period | 2027-01-01 00:00 to 2027-01-31 23:59 |
| Shared conditions | Country is one of the list (JP) |

Table 2 shows an example in which three users open a product page during the delivery period of the popup in Table 1.

| Visitor ID | Language | Country | Popup |
| --- | --- | --- | --- |
| v-7f3a | ja-JP | JP | Shown |
| v-2c9d | en-US | JP | Shown |
| v-91be | ja-JP | US | Not shown |

v-2c9d uses the device in English but uses the service from Japan, so the user can use the coupon. v-91be uses Japanese but uses the service from the United States, so the user cannot receive the products of the coupon.

## Out of scope

- Targeting popups by prefecture or city
- Targeting popups by the country where the user lives or by nationality
- Finding the actual country of users who use a VPN

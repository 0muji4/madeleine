# DD: Delivery conditions on country

## Background

PRD: Delivery conditions on country requires the delivery server to accept the registration of conditions on the country in the audience (R1). The country is the country of the place where the user is at that time, and the delivery server finds it from the IP address of the request.

The delivery server accepts events on a path of the same origin as the website, and the website's load balancer routes the requests for that path to the delivery server. Therefore, the IP address that the delivery server sees as the peer of the connection belongs to the load balancer, not to the user. In addition, the delivery server must show the popup within 1 second of the behavior conditions being met, so finding the country must also finish in a short time on every decision.

The question this DD answers is how the delivery server, behind the load balancer, should learn the user's IP address, and how it should find the country from it.

## Overview

The delivery server checks the country condition in the following order.

1. In the settings of the delivery server, the engineer specifies a database file that holds the mapping from IP addresses to countries, and the number of proxies in front of the delivery server.
2. Each time the delivery server accepts events, it takes the IP address at the position from the right of the X-Forwarded-For header that corresponds to the number of proxies as the user's IP address (Q2).
3. The delivery server finds the country of that IP address with the database loaded into memory (Q1).
4. When the delivery server decides which popup to show, it compares the country with the rows in the audience of each popup.

In this design, the following two points involve a trade-off between alternatives and require a decision.

- How to find the country (Q1, R1): The delivery server does not query an external service on every decision. In exchange, the engineer obtains and updates the database file.
- How to receive the IP address (Q2, R1): A header that the user sent cannot fake the country. In exchange, the engineer sets the number of proxies in front of the delivery server.

## Q1 How to find the country

Under R1, the delivery server must know the user's country each time it decides which popup to show. The decision happens on every page view and every event of a behavior condition.

### Chosen design: Look up a database file that the engineer provides in the memory of the delivery server

The engineer obtains a file in MMDB format that holds the mapping from IP addresses to countries, and specifies its path in the settings of the delivery server. MMDB is a format that MaxMind published, and MaxMind GeoLite2, IPinfo Lite, and DB-IP Lite, which are distributed for free, all distribute files in this format. The delivery server loads the file into memory when it starts, and looks it up by IP address for each request. This lookup uses no network, so it adds almost no time to the decision. In addition, the delivery server does not send users' IP addresses to an external service.

With this method, the engineer needs to choose a distributor of the database, obtain the file under its terms of use, and update it regularly. The assignment of IP addresses changes, so an old file gets the country wrong more often.

### Rejected alternative: Query an external IP address service on every decision

Another option is for the delivery server, on every decision, to send the IP address to a web API of IPinfo or MaxMind and receive the country. With this method, the engineer does not need to update a file, and the country is always found with fresh data.

However, with this method, one request to the outside is added to every decision, and its waiting time is included in showing the popup within 1 second. If the external service stops, the delivery server cannot find the country. In addition, the delivery server would send the IP addresses of all users to the external service. Therefore, we choose the chosen design.

### Rejected alternative: Use a country header that a CDN adds

CloudFront and Cloudflare can add a header with the user's country to requests. If the website is behind one of them, the delivery server can learn the country just by reading the header, and the engineer does not need to provide a database.

However, this method can be used only when the website is behind such a CDN. An Application Load Balancer does not add a country header to requests. The delivery server must meet R1 regardless of how the website is set up, so we choose the chosen design.

## Q2 How to receive the IP address

The load balancer adds the user's IP address to the X-Forwarded-For header and passes it to the delivery server. By default, an Application Load Balancer appends the IP address of the peer that connected to the end of the X-Forwarded-For header already in the request ([AWS](https://docs.aws.amazon.com/elasticloadbalancing/latest/application/x-forwarded-headers.html)). Therefore, the values that the user sent on their own remain on the left side of the header.

### Chosen design: Use the address at the position from the right that corresponds to the number of trusted proxies

The engineer sets the number of proxies in front of the delivery server. It is 1 when only an Application Load Balancer is in front, and 2 when CloudFront and an Application Load Balancer are in front. The delivery server takes the IP address at that position from the right of the X-Forwarded-For header as the user's IP address. The values on the right side were added by proxies that the engineer manages, so the user cannot rewrite them ([MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/X-Forwarded-For)). When the number of proxies is 0, the delivery server does not read the header and uses the IP address of the peer that connected.

### Rejected alternative: Use the leftmost address of the X-Forwarded-For header

Another option is for the delivery server to take the leftmost IP address of the X-Forwarded-For header as the user's. With this method, the engineer does not need to set the number of proxies.

However, when the user sends an X-Forwarded-For header, its value remains on the left. If a user in the United States sends a Japanese IP address, the coupon only for Japan is shown, and limiting the countries in R1 loses its meaning. Therefore, we choose the chosen design.

## Detailed design

### Loading and updating the database

The delivery server loads the database file when it starts. After that, the delivery server checks the modification time of the file every hour, and if it has changed, loads it again and uses the new database from the next request. Therefore, the engineer can update it without stopping the delivery server, just by replacing the file. When no file is specified or the file cannot be loaded, the delivery server treats the country of every user as not found.

The delivery server reads the two-letter country code of ISO 3166-1 from each record of the database. The shape of the records differs by distributor. MaxMind GeoLite2 and DB-IP Lite hold the country code in the nested country.iso\_code ([DB-IP](https://db-ip.com/db/format/ip-to-country-lite/mmdb.html)). IPinfo Lite holds the country code in the flat country\_code, and the country name in country ([IPinfo](https://ipinfo.io/developers/ipinfo-lite-database)). Therefore, the delivery server reads either country.iso\_code or country\_code, and does not read country of IPinfo Lite.

### Check

The delivery server finds the country per request and, as with the language, compares it with the rows on the country in the audiences. It uppercases country codes before comparing. For requests whose country could not be found, the delivery server treats the country as "no value", which matches only when the list includes "no value". The delivery server records neither the country nor the IP address in the events table.

### Registration page

In the input fields of the audience, the delivery server lets the marketer also choose the country as the kind of a row. The marketer chooses "is one of" or "is none of", and enters country codes separated by commas. To include "no value" in the list, the marketer checks the checkbox next to the list. The delivery server checks that each country code consists of two letters. When the database is not loaded, the delivery server shows on the registration page that the country of every user is "no value".

## Out of scope

- Aggregating the recorded events by country
- Having the delivery server download the database file by itself

## References

- AWS, "[HTTP headers and Application Load Balancers](https://docs.aws.amazon.com/elasticloadbalancing/latest/application/x-forwarded-headers.html)", Elastic Load Balancing User Guide
- MDN, "[X-Forwarded-For](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/X-Forwarded-For)"
- MaxMind, "[Geolocation accuracy](https://support.maxmind.com/hc/en-us/articles/4407630607131)"
- DB-IP, "[IP to Country Lite MMDB format](https://db-ip.com/db/format/ip-to-country-lite/mmdb.html)"
- IPinfo, "[IPinfo Lite Database Developer Resource](https://ipinfo.io/developers/ipinfo-lite-database)"

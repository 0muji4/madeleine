# DD: Operator pages

## Background

PRD: Operator pages requires the delivery server to show the operator pages in the browsers of operators' devices (R1) and to show them only to operators who have logged in (R2). An operator is a marketer or an engineer who can log in to the operator pages. The PRD also requires the delivery server to let engineers add and stop operators, and not to show the operator pages from the next request of a stopped operator (R3).

Until now, the delivery server has exposed the viewing pages only on a loopback address, which limited the people who can open them to engineers who can log in to the host. To meet R1, the operator pages have to be where operators' devices can reach them, and requests from third parties also arrive there. In addition, R2 requires that the operator pages stay hidden even when third parties repeatedly try to log in or lead operators to a fake login page.

The operator pages include inputs for the audience of a popup, where marketers add and remove rows, and the numbers of the live view, which change every 5 seconds. So that we do not have to build such inputs and tables from scratch, we draw every operator page with Material UI, a library of React components. A script that runs in the browser creates the pages drawn with Material UI. Therefore, the delivery server has to pass the values that it stores to the script.

The question this DD answers is where the delivery server exposes the operator pages, how it verifies that the person who sent a request is an operator, and how it exchanges the values on the pages with the script.

## Overview

The delivery server shows the operator pages as follows (Figure 1).

1. An engineer prepares a host name for the operator pages that differs from the website's, for example admin.example.com. The load balancer forwards the requests to this host name to the delivery server's listener for the operator pages (Q2).
2. An engineer runs a command on the delivery server's host to add an operator. The command prints a URL that works once, with which the operator registers a passkey.
3. The operator opens the URL received from the engineer on their own device and registers a passkey (Q1).
4. The operator opens the operator pages and logs in with the passkey. After verifying the login, the delivery server creates a session and gives the session cookie to the browser.
5. The delivery server checks the session at every request and returns the values on the operator pages only to requests with a valid session (Q3).
6. When an engineer stops an operator with a command, the delivery server deletes the operator's passkeys and sessions.

![Figure 1: Architecture of the operator pages](images/dd-operator-pages-1.svg)

Figure 1: Architecture of the operator pages. The left shows the people who use the website and the operator pages, the center shows the organization's load balancer, and the right shows the delivery server. The colored frame is the part that the questions of this DD determine. The text in parentheses shows the question that determines each point.

In this architecture, the following three points involve a trade-off between alternatives and require a decision.

- How to verify operators (Q1, R2): Operators need devices that support passkeys. In exchange, third parties cannot log in by trying repeatedly or by leading operators to a fake login page.
- Where to expose the operator pages (Q2, R1, R2): The organization adds one host name. In exchange, the operator pages are isolated from the scripts that run on the website.
- How to exchange the values on the pages (Q3, R1): Every page needs JavaScript. In exchange, only the script handles the values while they are being entered.

## Q1 How to verify operators

Third parties can also open the login page of the operator pages. Because of R2, the delivery server has to prevent third parties both from logging in by trying repeatedly and from leading operators to a fake login page. In addition, this product is open source software that each organization runs on its own server, so the authentication infrastructure that organizations already use differs by organization.

### Chosen design: Verify operators with passkeys

Operators register passkeys on their own devices. A passkey is a pair of a private key and a public key that the device creates. The private key stays with the operator, and the delivery server receives only the public key. At login, the operator proves their identity with a fingerprint or by unlocking the device. The device signs a random value sent by the delivery server with the private key, and the delivery server verifies the signature with the stored public key.

The private key cannot be guessed and is never stored on the delivery server, so third parties cannot log in no matter how often they try. In addition, browsers let a passkey be used only on the site where it was registered. Therefore, even if an operator opens a fake login page, that page cannot use the passkey for the operator pages ([MDN](https://developer.mozilla.org/en-US/docs/Web/Security/Authentication/Passkeys)).

In exchange, operators need devices that support passkeys. Passkeys work on devices with Windows 10, macOS Ventura, Android 9, iOS 16 or later, and in Chrome 109, Safari 16, Edge 109, Firefox 122 or later ([Google](https://support.google.com/accounts/answer/13548313?hl=en)). An operator who registered a passkey on a smartphone can log in on another computer by scanning the QR code shown there with the smartphone, so the operator can open the operator pages on a new computer without asking an engineer. However, an operator who loses every device with a registered passkey can no longer log in. In that case, an engineer reissues the registration URL for that operator.

### Rejected design: Verify operators with passwords

Another possible method is for operators to enter an email address and a password. With this method, operators can log in from any device with steps they are used to.

However, if an operator uses the same password on another service, third parties can log in with a password leaked from that service. A password entered on a fake login page also ends up with third parties. A limit on the number of failed logins prevents only guessing. Even with a one-time code shown on a smartphone, when an operator enters the code on a fake login page, third parties can immediately use the code to log in. All of these violate R2.

### Rejected design: Delegate to the organization's identity provider

Another possible method is to verify operators with the organization's identity provider, such as Google Workspace or Microsoft Entra ID, and have the delivery server receive the result through OpenID Connect. Metabase, an analytics tool that organizations can run on their own servers, also supports this method ([Metabase](https://www.metabase.com/docs/latest/people-and-groups/authenticating-with-oidc)). With this method, when a marketer moves to another team, the organization only has to stop the account in the identity provider to stop access to the operator pages as well.

However, if this were the only method, organizations without an identity provider could not use the operator pages, which violates R1. Even in organizations that have one, engineers would need to register the delivery server with the identity provider and configure the issued secret in the delivery server. With passkeys, every organization can meet R2 with only the delivery server and the operators' devices. Therefore, we verify operators with passkeys.

## Q2 Where to expose the operator pages

The delivery server accepts events at /madeleine/ on the same origin as the website (DD: Collecting events). Because of R1, operators' devices have to reach the operator pages as well. In contrast, the pages of the website run not only the scripts that engineers wrote but also third-party tags added through a tag manager. Because of R2, these scripts must not read the operator pages with an operator's session either.

### Chosen design: Expose them on a host name that differs from the website's

An engineer prepares one host name for the operator pages and adds a rule to the load balancer that forwards the requests to this host name to the delivery server's listener for the operator pages. The delivery server listens for the operator pages on a port separate from the one that receives events, so the operator pages cannot be reached through the website's host name.

The operator pages are then on a different origin from the website. Browsers prohibit a script on one origin from reading the pages of another origin, so the scripts that run on the website cannot read the operator pages, even in a browser that is logged in to them.

In exchange, the organization has to prepare a host name and its certificate and add a rule to the load balancer. This work is needed only once, when the organization introduces the delivery server.

### Rejected design: Expose them at a path on the same origin as the website

Another possible method is to put the operator pages at /madeleine/admin/ on the same origin as the website. The website's load balancer already forwards the requests for /madeleine/ to the delivery server, so the organization does not have to add anything.

However, with this method, all the scripts that run on the website run on the same origin as the operator pages. When an operator opens the website in a browser that is logged in to the operator pages, third-party tags can read the operator pages with the operator's session. This violates R2.

### Rejected design: Keep them on a loopback address and connect from each device

Another possible method is to keep exposing the operator pages only on a loopback address and have operators connect through a VPN or port forwarding. With this method, requests from third parties do not reach the operator pages.

However, operators would have to set up connection software and keys on each device. Marketers would have to ask an engineer for help every time they use a new device, which violates R1.

## Q3 How to exchange the values on the pages

Material UI consists of React components, so a script that runs in the browser draws the pages. Therefore, we have to decide how the script receives the values that the delivery server stores, and how the delivery server receives the values that marketers enter. The values that marketers enter include the rows of conditions for the audience and image files.

### Chosen design: Exchange them through a JSON API

The delivery server returns the same HTML, which only loads the script, for the URL of every page. The script receives the values for the URL as JSON from /api/ and draws the page. When a marketer registers a popup, the script also sends the entered values as JSON.

When an entered value is invalid, the delivery server returns the field with the invalid value and the reason as JSON. The script keeps the values and the image that the marketer entered, and shows the reason below that field. The script also adds and removes the rows of conditions for the audience without sending a request to the delivery server.

Prometheus also embeds pages written with React in a Go program, and the pages call /api ([Prometheus](https://pkg.go.dev/github.com/prometheus/prometheus/web/ui)).

In exchange, every operator page needs JavaScript. In addition, because the delivery server embeds React and Material UI, the browser first loads a script of about 570 KB, as measured with a prototype.

### Rejected design: Embed the values in the HTML and send them with forms

Another possible method is for the delivery server to embed the values of a page in the HTML as JSON, from which the script draws the page. HTML forms send the entered values, so the script does not need code that converts the values to JSON and sends them.

However, with this method, the browser loads the page again every time a marketer sends a form. When an entered value is invalid, the delivery server has to return the page with all the received values embedded again, and has to store the chosen image beforehand. The code that handles the values while they are being entered then remains in both the script and the delivery server.

## Detailed design

### Adding and stopping operators

Engineers run the following three commands on the delivery server's host. Only engineers can log in to the host, so only engineers can run the commands. The first operator is added in the same way.

| Command | What the delivery server does |
| --- | --- |
| Add | Stores the operator with a name and prints a registration URL |
| Reissue the registration URL | Prints a new registration URL for an existing operator and invalidates the unused one |
| Stop | Deletes the operator, together with the operator's passkeys, sessions, and unused registration URL |

A registration URL contains a random value that cannot be guessed, and becomes invalid after it is used once or 24 hours after it is issued. Anyone who receives the URL can register a passkey, so limiting the number of uses and the time keeps the URL useless if others see it later. The random value is in the part of the URL after `#`. Browsers do not send this part to servers, so the value does not remain in the logs of the load balancer. The registration URL is used only to register the first passkey. An operator who has logged in can add a passkey of the device in use from the operator pages.

### Host name on which passkeys can be used

The delivery server sets the host name on which passkeys can be used (the RP ID) to the host name of the operator pages. If the RP ID were a parent domain such as example.com, other sites in the same domain, such as www.example.com, could also use the passkeys for the operator pages. With the host name of the operator pages, only the operator pages can use the passkeys ([web.dev](https://web.dev/articles/webauthn-rp-id)).

### Checking that the operator was verified

At every registration and login, the delivery server requires the browser to verify the operator with a fingerprint or by unlocking the device (it sets userVerification to required). The device includes a value that shows whether it verified the operator (the UV flag) in the data that it signs. The delivery server checks this value together with the signature and rejects responses without the verification. If the delivery server only required the verification without checking it, a response that skipped the verification could also log in. Unit 42, the research team of Palo Alto Networks, demonstrated an attack in which malware on a user's device abuses passkeys synced to a Google account, and lists this requirement and check as a countermeasure on the service side ([Unit 42](https://unit42.paloaltonetworks.com/passwordless-authentication-security-risks/)).

The delivery server accepts the response to each random value once, within 5 minutes after it issued the value. Even if someone obtains a response that was used to log in, they cannot log in by sending it again.

### Sessions

At every login, the delivery server creates a random value that cannot be guessed as the session value, and stores its hash in PostgreSQL together with the operator. The delivery server checks the stored session at every request, so it rejects the requests of a stopped operator from the very next one (R3).

A session becomes invalid 24 hours after the login. The NIST guidelines recommend reauthentication within 24 hours for the strength that verifies a person with two factors (AAL2) ([NIST](https://pages.nist.gov/800-63-4/sp800-63b.html)). On each day of use, operators log in again once with a fingerprint or by unlocking the device. Operators can also log out from the operator pages, so that nobody can use the operator pages on a shared device after them. When an operator logs out, the delivery server deletes the session.

The delivery server puts the session value in a cookie whose name starts with \_\_Host-, with Secure, HttpOnly, and SameSite=Lax. Sites on other host names cannot set a cookie whose name starts with \_\_Host- ([MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie)). With HttpOnly, even the scripts of the operator pages cannot read the value of the cookie.

The HTML of the pages and the script do not contain the behavior of users or the registered popups, so the delivery server returns them also to people who have not logged in. The delivery server checks the session at every request to /api/, and returns 401 if there is no valid session. When the script receives 401, it shows the login screen.

### Accepted requests

On the listener for the operator pages, the delivery server accepts only requests whose Host header matches the host name of the operator pages.

In addition, among the requests that change values, the delivery server accepts only those whose Origin header matches the origin of the operator pages. This prevents another site opened in an operator's browser from sending a form to the operator pages and rewriting values. SameSite=Lax on the cookie alone does not fully prevent this. Although admin.example.com and www.example.com are different origins, browsers treat them as the same site, so a form sent from the website carries the session cookie.

For the same reason, the session cookie is also sent when the website shows the operator pages in a frame. The delivery server prohibits other sites from showing the operator pages in a frame with the frame-ancestors directive of the Content-Security-Policy header ([MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/frame-ancestors)). This prevents a script on the website from hiding the operator pages behind something else and making an operator click a button there unknowingly.

### Allowing styles

Material UI adds the styles of its components to the page as style elements. If the Content-Security-Policy header prohibited all style elements, the styles of Material UI would not apply.

Each time the delivery server returns a page, it creates a random value that cannot be guessed (a nonce) and puts it in style-src of the Content-Security-Policy header and in the HTML of the page. The script gives this value to the style elements that it adds. The browser applies only the style elements whose value matches. The official documentation of Material UI describes this method ([Material UI](https://mui.com/material-ui/guides/content-security-policy/)). We do not use 'unsafe-inline', which allows every style element.

### Checking values and generating the sentence

Only the delivery server has the code that checks the entered values and the code that describes the audience in a sentence. Each time the conditions for the audience change, the script sends the conditions to the delivery server and shows the sentence that it returns. If the same rules were written in both Go and TypeScript, the sentence on the page and the actual audience would differ when only one of them is changed.

### Look

The operator pages use the standard components and colors of Material UI. Madeleine has no product colors, so there is no reason to change the standard ones. However, the background of the menu has the same color as the page instead of the standard blue. On the standard blue background, the contrast ratio of the menu items that are not selected is 2.6:1, which is below the 4.5:1 that WCAG 2.2 requires. The labels of buttons and menu items appear as they are written, not in all capitals as they do by default.

The pages use the light or the dark colors of Material UI, whichever the operator chose in the settings of the device. Because the pages follow that setting, they have no switch of their own. The preview of a popup has the same colors in both cases, because the SDK shows the popup to users in those colors.

The text uses the fonts installed on the operator's device. Dates and times are entered with the inputs that browsers provide. On the pages for registering and changing popups, the save button stays at the top of the screen. The conditions on event parameters are inside the condition on behavior to which they belong. On devices with a narrow screen, the inputs are stacked vertically.

### Building the script

The script of the operator pages is written in TypeScript in an npm package separate from the SDK (operator-pages/), so that websites that use the SDK do not load React and Material UI.

The bundled script is in the repository and is embedded in the program of the delivery server. Engineers who build the delivery server do not need Node.js. CI bundles the script again and checks that it matches the file in the repository. The license texts of React and Material UI are distributed together with the script.

### Viewing pages

The delivery server moves the page that lists users and the page that shows the events of one user to the operator pages, and stops exposing them on a loopback address. Engineers also log in with passkeys to open these pages.

## References

- MDN, "[Passkeys](https://developer.mozilla.org/en-US/docs/Web/Security/Authentication/Passkeys)"
- MDN, "[Set-Cookie](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie)"
- MDN, "[Content-Security-Policy: frame-ancestors](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/frame-ancestors)"
- Google, "[Sign in with a passkey instead of a password](https://support.google.com/accounts/answer/13548313?hl=en)", Google Account Help
- web.dev, "[RP ID](https://web.dev/articles/webauthn-rp-id)"
- NIST, "[SP 800-63B-4](https://pages.nist.gov/800-63-4/sp800-63b.html)"
- Metabase, "[Authenticating with OIDC](https://www.metabase.com/docs/latest/people-and-groups/authenticating-with-oidc)"
- Unit 42, "[Pass the Passkey: A Novel Attack Surface in Passwordless Authentication](https://unit42.paloaltonetworks.com/passwordless-authentication-security-risks/)", Palo Alto Networks
- Material UI, "[Content Security Policy (CSP)](https://mui.com/material-ui/guides/content-security-policy/)"
- Material UI, "[Dark mode](https://mui.com/material-ui/customization/dark-mode/)"
- Prometheus, "[web/ui](https://pkg.go.dev/github.com/prometheus/prometheus/web/ui)"

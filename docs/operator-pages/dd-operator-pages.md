# DD: Operator pages

## Background

PRD: Operator pages requires the delivery server to show the operator pages in the browsers of operators' devices (R1) and to show them only to operators who have logged in (R2). An operator is a marketer or an engineer who can log in to the operator pages. The PRD also requires the delivery server to let engineers add and stop operators, and not to show the operator pages from the next request of a stopped operator (R3).

Until now, the delivery server has exposed the viewing pages only on a loopback address, which limited the people who can open them to engineers who can log in to the host. To meet R1, the operator pages have to be where operators' devices can reach them, and requests from third parties also arrive there. In addition, R2 requires that the operator pages stay hidden even when third parties repeatedly try to log in or lead operators to a fake login page.

The question this DD answers is where the delivery server exposes the operator pages, and how it verifies that the person who sent a request is an operator.

## Overview

The delivery server shows the operator pages as follows (Figure 1).

1. An engineer prepares a host name for the operator pages that differs from the website's, for example admin.example.com. The load balancer forwards the requests to this host name to the delivery server's listener for the operator pages (Q2).
2. An engineer runs a command on the delivery server's host to add an operator. The command prints a URL that works once, with which the operator registers a passkey.
3. The operator opens the URL received from the engineer on their own device and registers a passkey (Q1).
4. The operator opens the operator pages and logs in with the passkey. After verifying the login, the delivery server creates a session and gives the session cookie to the browser.
5. The delivery server checks the session at every request and returns the operator pages only to requests with a valid session.
6. When an engineer stops an operator with a command, the delivery server deletes the operator's passkeys and sessions.

![Figure 1: Architecture of the operator pages](images/dd-operator-pages-1.svg)

Figure 1: Architecture of the operator pages. The left shows the people who use the website and the operator pages, the center shows the organization's load balancer, and the right shows the delivery server. The colored frame is the part that the questions of this DD determine. The text in parentheses shows the question that determines each point.

In this architecture, the following two points involve a trade-off between alternatives and require a decision.

- How to verify operators (Q1, R2): Operators need devices that support passkeys. In exchange, third parties cannot log in by trying repeatedly or by leading operators to a fake login page.
- Where to expose the operator pages (Q2, R1, R2): The organization adds one host name. In exchange, the operator pages are isolated from the scripts that run on the website.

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

Registering a passkey and logging in need to call a JavaScript API of the browser (WebAuthn). Therefore, only these two pages use JavaScript. The other operator pages work with only the HTML that the delivery server generates.

### Checking that the operator was verified

At every registration and login, the delivery server requires the browser to verify the operator with a fingerprint or by unlocking the device (it sets userVerification to required). The device includes a value that shows whether it verified the operator (the UV flag) in the data that it signs. The delivery server checks this value together with the signature and rejects responses without the verification. If the delivery server only required the verification without checking it, a response that skipped the verification could also log in. Unit 42, the research team of Palo Alto Networks, demonstrated an attack in which malware on a user's device abuses passkeys synced to a Google account, and lists this requirement and check as a countermeasure on the service side ([Unit 42](https://unit42.paloaltonetworks.com/passwordless-authentication-security-risks/)).

The delivery server accepts the response to each random value once, within 5 minutes after it issued the value. Even if someone obtains a response that was used to log in, they cannot log in by sending it again.

### Sessions

At every login, the delivery server creates a random value that cannot be guessed as the session value, and stores its hash in PostgreSQL together with the operator. The delivery server checks the stored session at every request, so it rejects the requests of a stopped operator from the very next one (R3).

A session becomes invalid 24 hours after the login. The NIST guidelines recommend reauthentication within 24 hours for the strength that verifies a person with two factors (AAL2) ([NIST](https://pages.nist.gov/800-63-4/sp800-63b.html)). On each day of use, operators log in again once with a fingerprint or by unlocking the device. Operators can also log out from the operator pages, so that nobody can use the operator pages on a shared device after them. When an operator logs out, the delivery server deletes the session.

The delivery server puts the session value in a cookie whose name starts with \_\_Host-, with Secure, HttpOnly, and SameSite=Lax. Sites on other host names cannot set a cookie whose name starts with \_\_Host- ([MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Set-Cookie)). With HttpOnly, even the scripts of the operator pages cannot read the value of the cookie.

### Accepted requests

On the listener for the operator pages, the delivery server accepts only requests whose Host header matches the host name of the operator pages.

In addition, among the requests that change values, the delivery server accepts only those whose Origin header matches the origin of the operator pages. This prevents another site opened in an operator's browser from sending a form to the operator pages and rewriting values. SameSite=Lax on the cookie alone does not fully prevent this. Although admin.example.com and www.example.com are different origins, browsers treat them as the same site, so a form sent from the website carries the session cookie.

For the same reason, the session cookie is also sent when the website shows the operator pages in a frame. The delivery server prohibits other sites from showing the operator pages in a frame with the frame-ancestors directive of the Content-Security-Policy header ([MDN](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Content-Security-Policy/frame-ancestors)). This prevents a script on the website from hiding the operator pages behind something else and making an operator click a button there unknowingly.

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

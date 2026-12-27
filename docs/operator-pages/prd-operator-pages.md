# PRD: Operator pages

## Background

When marketers come up with an idea for an engagement, they want to check the behavior of real users on their own devices and design the engagement to match that behavior. For example, a marketer checks which pages the users who left items in the cart without buying them had viewed before that, and then decides on which page to show a coupon.

However, only engineers who can log in to the delivery server's host can open the pages that show the behavior of users. An engineer forwards a port of the host to their own machine and opens the pages there (DD: Retaining and viewing events). These pages have no authentication and show the behavior of users, so they cannot be exposed where anyone can open them.

That is, marketers ask an engineer for help every time they check the behavior of users. Even if we build pages for registering engagements and checking their effectiveness, marketers cannot open them by themselves as long as the pages are in the same place. To solve this problem, we introduce operator pages that only marketers and engineers who have logged in can open.

## Approach

The delivery server moves the pages that show the behavior of users to the operator pages, which it shows only to people who have logged in. Marketers open the operator pages in the browsers of their own devices and log in. When we later build pages that marketers use, such as the pages for registering engagements, we add them to the operator pages. Table 1 compares the steps to open a page now and after this change.

Table 1: Steps to open a page that shows the behavior of users

| Who opens the page | Now | After this change |
| --- | --- | --- |
| Marketer | Asks an engineer, and receives the content of the page that the engineer opened | Logs in and opens the page in the browser of their own device |
| Engineer | Forwards a port of the host to their own machine and opens the page | Logs in and opens the page in the browser of their own device |
| Anyone else | Cannot open the page | Cannot open the page |

## New concepts

### Operator

An operator is a marketer or an engineer who can log in to the operator pages. Operators are different from users, who use the website and see engagements.

## Requirements

### Functional requirements

#### R1 The delivery server shows the operator pages in the browsers of operators' devices.

An operator opens the URL of the operator pages in the browser of their own device. If each device needed software to be installed or its network to be configured, marketers would have to ask an engineer for help every time they use a new device.

#### R2 The delivery server shows the operator pages only to operators who have logged in.

The operator pages show the behavior of each user. Once they include pages for registering engagements, anyone who can use the operator pages can also change what the website shows. In contrast, because of R1, requests to the operator pages also arrive from the browsers of people who are not operators. Therefore, the delivery server does not show the operator pages to third parties, even when they repeatedly try to log in or lead operators to a fake login page.

#### R3 The delivery server lets engineers add and stop operators.

Operators change every time a marketer joins or moves to another team. The delivery server runs on the organization's server, which engineers manage, so engineers also add and stop operators. After an engineer stops an operator, the delivery server does not show the operator pages from that operator's next request. If the operator pages still worked on a device that remains logged in, people who moved to another team or left the organization could see the behavior of users.

Table 2 shows an example in which three people open the operator pages. Sato moved to another team on February 1, 2027, and an engineer stopped Sato at 10:00 on the same day.

Table 2: Example in which three people open the operator pages

| Person | When they open the operator pages | Operator pages |
| --- | --- | --- |
| Tanaka (operator) | 2027-02-01 09:00 | Shown after login |
| Sato (stopped operator) | 2027-02-01 10:01 | Not shown, even though Sato logged in at 9:00 |
| Someone who is not an operator | 2027-02-01 10:05 | Not shown |

## Out of scope

- Limiting the pages and operations that each operator can use
- Showing a history of who did what and when
- Logging in with accounts that the organization uses in other systems

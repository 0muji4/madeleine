# DD: Popup priority

## Background

PRD: Popup priority requires the delivery server to accept, for each popup, the registration of a priority of "high", "medium", or "low" (R1), and to choose the popup with the highest priority when several popups that have not been shown match the delivery conditions (R2). Among popups with the same priority, the delivery server chooses the one with the newest registration time, as before.

Each time the delivery server returns a decision, it reads the popups that have not been shown and match the delivery period and the target page, newest registration first. The delivery server checks their behavior conditions in that order, and chooses the first popup that meets them. Therefore, what priorities need is to put the priority at the front of this order.

## Overview

The delivery server and the SDK show popups with priorities in the following order.

1. The marketer chooses a priority for each popup. The delivery server stores the priority in the popup's row.
2. Each time it returns a decision, the delivery server reads the candidates by highest priority first, and newest registration first among the same priority. The delivery server checks their behavior conditions in that order, and chooses the first popup that meets them.
3. The SDK shows the popup of the last decision that arrived on the same page, as before.

This architecture has no decision with a trade-off between options. Changing the order does not change the process that checks behavior conditions or the process that returns decisions.

## Detailed design

### Storing the priority

The delivery server adds a priority column to the row of a popup. The value is an integer, 1 for "low", 2 for "medium", and 3 for "high", with a default of 2. The delivery server adds the column with this default, so the popups registered so far become "medium". When PostgreSQL adds a column with a non-volatile default, it stores the default in the table's metadata and does not rewrite the existing rows ([PostgreSQL](https://www.postgresql.org/docs/current/sql-altertable.html)). The priority is an integer because the delivery server can then read the candidates by highest priority first just by sorting the values in descending order.

### Order of the candidates

The delivery server orders the SQL statement that reads the candidates by priority descending, then registration time descending. The delivery server checks the behavior conditions in this order, and stops checking when it chooses the first popup that meets them. Therefore, the conditions of popups with higher priorities are checked first.

When the user is in the control group of the chosen popup, the delivery server returns a holdout, as before. The delivery server does not go on to popups with lower priorities, so a user in the control group is shown nothing on that page.

### SDK

The website and app SDKs do not change. The SDK replaces the waiting popup with the decision that arrives later on the same page. At each decision, the delivery server orders all candidates at that moment by priority again, so decisions that arrive later also keep the order of priorities. For example, when a user with no items in the cart opens a product page, the delivery server chooses the year-end sale popup, and the SDK waits to show it. When the user causes add_to_cart on that page, the delivery server takes both the coupon and the year-end sale as candidates, and chooses the coupon, whose priority is higher. The SDK replaces the waiting year-end sale popup with the coupon popup.

### Pages for operators

The delivery server adds to the form a field for choosing the priority from "high", "medium", and "low", with "medium" as the default. The list page adds a column that shows the priority of each popup.

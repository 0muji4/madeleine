# DD: Showing popups again

## Background

PRD: Showing popups again requires the delivery server to accept, for each popup, the registration of the days before showing it again (R1), and the website and the app to show the same popup again to users for whom the number of days × 24 hours have passed since the last display (R2). Popups without a number of days are shown to the same user only once, as before.

Each time the delivery server records a popup_impression or a popup_holdout, it adds one row to the table of shown popups and keeps the row without deleting it. This table has an index ordered by visitor ID, popup ID, and time of display. Therefore, the delivery server can find how long ago the last display was with the current records and index as they are. What showing popups again needs is to delimit, by the number of days, the range of display records that remove a popup from the candidates, and to delimit the period during which the SDK remembers the IDs of shown popups.

## Overview

The delivery server and the SDK show a popup with days before showing again in the following order.

1. For each popup, the marketer chooses "Show to the same user only once" or "Show again N days after the last display". The delivery server stores the number of days in the popup's row.
2. When the delivery server chooses the popup to show, it removes from the candidates the popups with a display record for that user later than the number of days × 24 hours before the time of evaluation. For popups without a number of days, it removes them by the display records since the start of the delivery period, as before.
3. The SDK remembers the IDs of shown popups together with the time of display, and forgets the IDs after 24 hours.

This architecture has no decision with a trade-off between options. The table of shown popups already adds one row per display, so the choice between overwriting the record and adding to it does not arise.

## Detailed design

### Storing the number of days

The delivery server adds a column of the days before showing again to the row of a popup. The number of days is an integer from 1 to 365. A row without a value is a popup that is shown to the same user only once, and the rows of the popups registered so far have no value. The delivery server also accepts a number of days longer than the delivery period.

### Display records that remove a popup from the candidates

The delivery server removes from the candidates a popup that has a display record later than the latest of the following times.

1. The start of the delivery period
2. The start of the visitor ID's period, determined by linking user IDs
3. The number of days × 24 hours before the time of evaluation (only for popups with a number of days)

For example, for a user who was shown a popup with 7 days at 12-01 10:00, at the evaluation at 12-08 09:59 there is a record later than 12-01 09:59, so the delivery server removes the popup from the candidates. At the evaluation at 12-08 10:00 there is no record later than 12-01 10:00, so it puts the popup back among the candidates. The delivery server performs this search once, with the same index as before.

For users in the control group, the delivery server returns the holdout again each time the days pass, and the SDK sends a popup_holdout. This record also goes into the table of shown popups, so users in the control group are not shown the popup even after the days pass. In the comparison of effects, the delivery server counts from each user's earliest popup_impression or popup_holdout, as before.

### How long the SDK remembers shown IDs

The website's SDK, per tab, and the app's SDK, while the app runs, remember the IDs of shown popups and do not show popups with those IDs. The SDK remembers the IDs because the same popup can arrive on the next page or screen before the delivery server records the popup_impression. As things stand, a user who keeps the same tab open cannot be shown the same popup again even after the days pass.

Therefore, the SDK remembers the IDs of shown popups together with the time of display, and forgets an ID 24 hours after the display. 24 hours is the minimum of the days before showing again, so even if the SDK forgets an ID before the days pass, the records of the delivery server remove the popup from the candidates.

### Pages for operators

The delivery server adds to the form a choice between "Show to the same user only once" (the default) and "Show again ___ days after the last display". The marketer does not need to enter a number of days to show a popup only once. The list page shows a sentence such as "Shown again every 7 days" for popups with a number of days.

import type {Params} from './event.js';
import type {
  CollectResponse,
  Event,
  Popup,
} from './gen/madeleine/v1/collect_pb.js';
import {createPopupElements} from './popup_elements.js';
import {loadShownPopups, saveShownPopups} from './storage.js';

// A popup is shown again after 1 day at the earliest, so after 24 hours the records of the delivery server decide whether to show it again.
const shownPopupMemoryMs = 24 * 60 * 60 * 1000;

/**
 * Shows each popup that the delivery server decided for an event when the given time has passed since that event occurred.
 * A page shows at most one popup, and none while popups are suppressed.
 */
export class PopupScheduler {
  // Remember, for each event ID, the occurrence time (Unix time in milliseconds) of the events on the current page.
  private pageEvents = new Map<string, number>();
  private shownOnPage = false;
  private waiting:
    {popupId: string; timer: ReturnType<typeof setTimeout>} | undefined;
  // Keep the identifiers only in page memory so that a suppression left by a page ends when the next page loads.
  // Keep them across page views, because the next screen of a single-page application can start its suppression first.
  private readonly suppressing = new Set<string>();
  // The same popup can arrive on the next page of the same tab before the delivery server records the popup_impression or popup_holdout,
  // so remember per tab when each popup was shown.
  private readonly shown = new Map(Object.entries(loadShownPopups()));

  /** track sends displaying, clicking and closing a popup as events. */
  constructor(private readonly track: (name: string, params: Params) => void) {}

  /** Receives an event that occurred on the user's current page. A page view discards the popups of the previous page. */
  eventOccurred(event: Event): void {
    if (event.name === 'page_view') {
      clearTimeout(this.waiting?.timer);
      this.waiting = undefined;
      this.pageEvents = new Map();
      this.shownOnPage = false;
    }
    this.pageEvents.set(event.eventId, Number(event.occurredAtMs));
  }

  /**
   * Shows each popup in response triggered by an event on the current page when delayMs has passed since the triggering event occurred.
   * If it arrives after that time, it shows the popup at once. If a popup is waiting to be shown, a later one replaces it.
   * While popups are suppressed, it discards the popups.
   */
  receive(response: CollectResponse): void {
    for (const {eventId, popup, delayMs, holdout} of response.decisions) {
      const occurredAtMs = this.pageEvents.get(eventId);
      if (
        this.shownOnPage ||
        occurredAtMs === undefined ||
        popup === undefined ||
        this.shownRecently(popup.popupId)
      ) {
        continue;
      }
      if (this.suppressing.size > 0) {
        this.logDiscarded(popup.popupId);
        continue;
      }
      clearTimeout(this.waiting?.timer);
      this.waiting = {
        popupId: popup.popupId,
        timer: setTimeout(
          () => this.show(popup, holdout),
          occurredAtMs + delayMs - Date.now(),
        ),
      };
    }
  }

  /** Suppresses popups until endSuppression is called with every id passed here, and discards the popup waiting to be shown. */
  startSuppression(id: string): void {
    this.suppressing.add(id);
    if (this.waiting !== undefined) {
      clearTimeout(this.waiting.timer);
      this.logDiscarded(this.waiting.popupId);
      this.waiting = undefined;
    }
  }

  /** Removes id from the identifiers that suppress popups. */
  endSuppression(id: string): void {
    this.suppressing.delete(id);
  }

  private logDiscarded(popupId: string): void {
    console.info(
      `madeleine: discarded the popup ${popupId} because popups are suppressed for ${[...this.suppressing].sort().join(', ')}`,
    );
  }

  /** Reports whether this tab showed the popup whose ID is popupId within the past 24 hours. */
  private shownRecently(popupId: string): boolean {
    const shownAtMs = this.shown.get(popupId);
    return (
      shownAtMs !== undefined && Date.now() - shownAtMs < shownPopupMemoryMs
    );
  }

  private show(popup: Popup, holdout: boolean): void {
    this.waiting = undefined;
    this.shownOnPage = true;
    this.shown.set(popup.popupId, Date.now());
    saveShownPopups(Object.fromEntries(this.shown));
    const track = (name: string) => this.track(name, {popup_id: popup.popupId});
    // Treat a held-out popup like a shown one up to this point, so that the control group differs only in not seeing it.
    if (holdout) {
      track('popup_holdout');
      return;
    }
    showPopup(popup, track);
  }
}

function showPopup(popup: Popup, track: (name: string) => void): void {
  const {host, dialog, action, close} = createPopupElements(popup);
  action.addEventListener('click', () => track('popup_click'));
  close.autofocus = true;
  close.addEventListener('click', () => dialog.close());
  // A dialog opened with showModal closes on the Escape key and, when it closes, returns focus to the element that had it before it opened.
  dialog.addEventListener('close', () => {
    track('popup_close');
    host.remove();
  });

  document.body.append(host);
  dialog.showModal();
  track('popup_impression');
}

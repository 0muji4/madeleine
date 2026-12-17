import Foundation

/// Shows each popup that the delivery server decided for an event when the given time has passed since that event occurred,
/// if no screen view has occurred since the event. A screen shows at most one popup.
///
/// Call its methods only on `queue`.
final class PopupScheduler {
  /// Draws a popup. It calls the given function with popup_impression, popup_click and popup_close as the user sees and handles the popup.
  typealias Show = (Madeleine_V1_Popup, @escaping (String) -> Void) -> Void

  private let queue: DispatchQueue
  private let now: () -> Date
  private let show: Show
  /// Measures an interaction with a popup: the event name and the popup ID.
  var track: (String, String) -> Void = { _, _ in }

  // Remember the occurrence time of each event on the screen in front, by event ID.
  private var screenEvents: [String: Date] = [:]
  private var shownOnScreen = false
  private var timer: DispatchWorkItem?
  // The same popup can arrive on the next screen before the delivery server records the popup_impression or popup_holdout,
  // so remember the shown IDs while the app runs.
  private var shown: Set<String> = []

  init(queue: DispatchQueue, now: @escaping () -> Date = { Date() }, show: @escaping Show) {
    self.queue = queue
    self.now = now
    self.show = show
  }

  /// Discards the popups of the previous screen. Call it before the screen view of the new screen occurs.
  func screenChanged() {
    timer?.cancel()
    timer = nil
    screenEvents = [:]
    shownOnScreen = false
  }

  /// Receives an event that occurred on the screen in front.
  func eventOccurred(id: String, at occurredAt: Date) {
    screenEvents[id] = occurredAt
  }

  /// Shows each popup in `response` triggered by an event on the screen in front when its delay has passed since the event occurred.
  /// If it arrives after that time, it shows the popup at once. If a popup is waiting to be shown, a later one replaces it.
  func receive(_ response: Madeleine_V1_CollectResponse) {
    for decision in response.decisions {
      guard !shownOnScreen,
        let occurredAt = screenEvents[decision.eventID],
        decision.hasPopup,
        !shown.contains(decision.popup.popupID)
      else {
        continue
      }
      timer?.cancel()
      timer = nil
      let wait = occurredAt.addingTimeInterval(TimeInterval(decision.delayMs) / 1000).timeIntervalSince(now())
      if wait <= 0 {
        display(decision.popup, holdout: decision.holdout)
        continue
      }
      let item = DispatchWorkItem { [weak self] in
        self?.display(decision.popup, holdout: decision.holdout)
      }
      timer = item
      queue.asyncAfter(deadline: .now() + wait, execute: item)
    }
  }

  private func display(_ popup: Madeleine_V1_Popup, holdout: Bool) {
    timer = nil
    shownOnScreen = true
    shown.insert(popup.popupID)
    // Treat a held-out popup like a shown one up to this point, so that the control group differs only in not seeing it.
    if holdout {
      track("popup_holdout", popup.popupID)
      return
    }
    show(popup) { [weak self] name in
      self?.queue.async { self?.track(name, popup.popupID) }
    }
  }
}

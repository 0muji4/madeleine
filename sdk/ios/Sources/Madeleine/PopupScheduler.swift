import Foundation

/// Shows each popup that the delivery server decided for an event when the given time has passed since that event occurred
/// and its image has loaded, if no screen view has occurred since the event. A screen shows at most one popup,
/// and no screen shows one while popups are suppressed.
///
/// Call its methods only on `queue`.
final class PopupScheduler {
  /// Requests the image of a popup, and calls the given function on `queue` with the received data,
  /// or with nil if the popup has no image or the request fails.
  typealias Load = (Madeleine_V1_Popup, @escaping (Data?) -> Void) -> Void
  /// Draws a popup with its image. It calls the given function with popup_impression, popup_click and popup_close
  /// as the user sees and handles the popup.
  typealias Show = (Madeleine_V1_Popup, Data?, @escaping (String) -> Void) -> Void

  /// A popup that waits for its delay and its image.
  private final class Waiting {
    let popup: Madeleine_V1_Popup
    let holdout: Bool
    var due = false
    var loaded = false
    var image: Data?

    init(popup: Madeleine_V1_Popup, holdout: Bool) {
      self.popup = popup
      self.holdout = holdout
    }
  }

  private let queue: DispatchQueue
  private let now: () -> Date
  private let load: Load
  private let show: Show
  /// Measures an interaction with a popup: the event name and the popup ID.
  var track: (String, String) -> Void = { _, _ in }
  /// Writes a message to the developer log.
  var log: (String) -> Void = { _ in }

  // Remember the occurrence time of each event on the screen in front, by event ID.
  private var screenEvents: [String: Date] = [:]
  private var shownOnScreen = false
  private var waiting: Waiting?
  private var timer: DispatchWorkItem?
  private var suppressing: Set<String> = []
  // The same popup can arrive on the next screen before the delivery server records the popup_impression or popup_holdout,
  // so remember when each popup was shown while the app runs.
  private var shown: [String: Date] = [:]
  // A popup is shown again after 1 day at the earliest, so after 24 hours the records of the delivery server decide whether to show it again.
  private static let shownPopupMemory: TimeInterval = 24 * 60 * 60

  init(queue: DispatchQueue, now: @escaping () -> Date = { Date() }, load: @escaping Load, show: @escaping Show) {
    self.queue = queue
    self.now = now
    self.load = load
    self.show = show
  }

  /// Discards the popups of the previous screen. Call it before the screen view of the new screen occurs.
  func screenChanged() {
    timer?.cancel()
    timer = nil
    waiting = nil
    screenEvents = [:]
    shownOnScreen = false
  }

  /// Receives an event that occurred on the screen in front.
  func eventOccurred(id: String, at occurredAt: Date) {
    screenEvents[id] = occurredAt
  }

  /// Loads the image of each popup in `response` triggered by an event on the screen in front at once,
  /// and shows the popup when its delay has passed since the event occurred and the image has loaded.
  /// If a popup is waiting to be shown, a later one replaces it. While popups are suppressed, it discards the popups.
  func receive(_ response: Madeleine_V1_CollectResponse) {
    for decision in response.decisions {
      guard !shownOnScreen,
        let occurredAt = screenEvents[decision.eventID],
        decision.hasPopup,
        !shownRecently(decision.popup.popupID)
      else {
        continue
      }
      if !suppressing.isEmpty {
        logDiscarded(decision.popup.popupID)
        continue
      }
      timer?.cancel()
      timer = nil
      let next = Waiting(popup: decision.popup, holdout: decision.holdout)
      waiting = next
      let wait = occurredAt.addingTimeInterval(TimeInterval(decision.delayMs) / 1000).timeIntervalSince(now())
      if wait <= 0 {
        next.due = true
      } else {
        let item = DispatchWorkItem { [weak self] in
          next.due = true
          self?.displayIfReady(next)
        }
        timer = item
        queue.asyncAfter(deadline: .now() + wait, execute: item)
      }
      load(decision.popup) { [weak self] image in
        next.image = image
        next.loaded = true
        self?.displayIfReady(next)
      }
    }
  }

  /// Suppresses popups until `endSuppression(_:)` is called with every `id` passed here, and discards the popup waiting to be shown.
  func startSuppression(_ id: String) {
    suppressing.insert(id)
    guard let discarded = waiting else {
      return
    }
    timer?.cancel()
    timer = nil
    waiting = nil
    logDiscarded(discarded.popup.popupID)
  }

  /// Removes `id` from the identifiers that suppress popups.
  func endSuppression(_ id: String) {
    suppressing.remove(id)
  }

  private func logDiscarded(_ popupID: String) {
    log("discarded the popup \(popupID) because popups are suppressed for \(suppressing.sorted().joined(separator: ", "))")
  }

  /// Reports whether the app showed the popup whose ID is `popupID` within the past 24 hours.
  private func shownRecently(_ popupID: String) -> Bool {
    guard let shownAt = shown[popupID] else {
      return false
    }
    return now().timeIntervalSince(shownAt) < Self.shownPopupMemory
  }

  /// Displays `candidate` if it still waits on the screen in front, its delay has passed and its image has loaded.
  private func displayIfReady(_ candidate: Waiting) {
    guard waiting === candidate, candidate.due, candidate.loaded else {
      return
    }
    waiting = nil
    timer = nil
    shownOnScreen = true
    let popup = candidate.popup
    shown[popup.popupID] = now()
    // Treat a held-out popup like a shown one up to this point, so that the control group differs only in not seeing it.
    if candidate.holdout {
      track("popup_holdout", popup.popupID)
      return
    }
    show(popup, candidate.image) { [weak self] name in
      self?.queue.async { self?.track(name, popup.popupID) }
    }
  }
}

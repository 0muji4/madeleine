import Foundation

/// Creates events, holds them until the app calls start, and passes them to a `Sender` and a `PopupScheduler`.
///
/// Call its methods only on `queue`.
final class Client {
  /// The event name that the SDK gives to screen views.
  static let screenView = "screen_view"
  private static let conditionEventNamesKey = "madeleine.condition_event_names"

  let queue: DispatchQueue
  private let store: EventStore
  private let sender: Sender
  private let popups: PopupScheduler
  private let defaults: UserDefaults
  // Until the app calls start, the SDK does not know whether a user is logged in, so it holds the events in memory.
  private var started = false
  private var held: [Madeleine_V1_Event] = []
  // The user properties set before start, which the delivery server would otherwise store for the visitor ID instead of the logged-in user.
  private var heldProperties: [Madeleine_V1_UserProperty] = []
  // Keep the user ID only in memory, because the app passes it at every launch.
  private var userID = ""
  private var screenName = ""
  private var conditionEventNames: Set<String>

  init(queue: DispatchQueue, store: EventStore, sender: Sender, popups: PopupScheduler, defaults: UserDefaults) {
    self.queue = queue
    self.store = store
    self.sender = sender
    self.popups = popups
    self.defaults = defaults
    conditionEventNames = Set(defaults.stringArray(forKey: Self.conditionEventNamesKey) ?? [])
    sender.onResponse = { [weak self] response in
      self?.received(response)
    }
    popups.track = { [weak self] name, popupID in
      self?.record(name, params: ["popup_id": Madeleine_V1_Value.with { $0.stringValue = popupID }], at: Date())
    }
  }

  /// Measures an event that occurred at `occurredAt` on the screen in front.
  func record(_ name: String, params: [String: Madeleine_V1_Value], at occurredAt: Date) {
    var event = Madeleine_V1_Event()
    event.eventID = UUID().uuidString.lowercased()
    event.name = name
    event.params = params
    event.occurredAtMs = occurredAt.milliseconds
    event.screenName = screenName
    popups.eventOccurred(id: event.eventID, at: occurredAt)
    guard started else {
      held.append(event)
      return
    }
    event.userID = userID
    store.append(event)
    // Send the events that can trigger the delivery server to decide on a popup without waiting to batch them, so that the display is not delayed.
    if name == Self.screenView || conditionEventNames.contains(name) {
      sender.sendWithoutWaiting()
    } else {
      sender.sendSoon()
    }
  }

  /// Measures a screen view, and attaches `name` to the events that occur until the next screen view.
  func recordScreenView(_ name: String, at occurredAt: Date) {
    popups.screenChanged()
    screenName = name
    record(Self.screenView, params: [:], at: occurredAt)
  }

  /// Attaches `userID` to the events held so far and to later events, and sends the stored events and user properties.
  func start(userID: String) {
    self.userID = userID
    started = true
    for var event in held {
      event.userID = userID
      store.append(event)
    }
    held = []
    heldProperties.forEach(store.setUserProperty)
    heldProperties = []
    sender.send()
  }

  /// Stores `property` and sends it as soon as 0.5 seconds have passed since the previous request.
  func setUserProperty(_ property: Madeleine_V1_UserProperty) {
    guard started else {
      heldProperties.append(property)
      return
    }
    store.setUserProperty(property)
    sender.sendWithoutWaiting()
  }

  func setUserID(_ userID: String) {
    self.userID = userID
  }

  /// Sends the stored events at once.
  func send() {
    sender.send()
  }

  /// Sends all the stored events, and calls `done` when no events are left or a request fails.
  func sendAll(then done: @escaping () -> Void) {
    sender.sendAll(then: done)
  }

  private func received(_ response: Madeleine_V1_CollectResponse) {
    conditionEventNames = Set(response.conditionEventNames)
    defaults.set(response.conditionEventNames, forKey: Self.conditionEventNamesKey)
    popups.receive(response)
  }
}

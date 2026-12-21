import XCTest

@testable import Madeleine

final class ClientTests: XCTestCase {
  private let launchedAt = Date(timeIntervalSince1970: 1_797_160_920)

  func testAttachesTheUserIDToTheEventsBeforeStart() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    // Give the clock of the launch, so that the sender does not drop the events as older than 72 hours.
    let sender = Sender(
      queue: queue, store: store, transport: transport, visitorID: "QH4X7KD2MZB6JW3RNT5YPVLC2E", now: { self.launchedAt })
    let popups = PopupScheduler(queue: queue, load: { _, loaded in loaded(nil) }, show: { _, _, _ in })
    let client = Client(
      queue: queue, store: store, sender: sender, popups: popups, defaults: try XCTUnwrap(UserDefaults(suiteName: #function)))
    let want = [["screen_view", "u-1001"], ["add_to_cart", "u-1001"]]

    var storedBeforeStart: [Madeleine_V1_Event] = []
    queue.sync {
      client.recordScreenView("HomeViewController", at: launchedAt)
      client.record("add_to_cart", params: [:], at: launchedAt.addingTimeInterval(1))
      storedBeforeStart = store.events
      client.start(userID: "u-1001")
    }

    XCTAssertEqual(storedBeforeStart, [])
    XCTAssertEqual(store.events.map { [$0.name, $0.userID] }, want)
  }

  func testAttachesTheScreenNameOfTheLastScreenView() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    // Give the clock of the launch, so that the sender does not drop the events as older than 72 hours.
    let sender = Sender(
      queue: queue, store: store, transport: transport, visitorID: "QH4X7KD2MZB6JW3RNT5YPVLC2E", now: { self.launchedAt })
    let popups = PopupScheduler(queue: queue, load: { _, loaded in loaded(nil) }, show: { _, _, _ in })
    let client = Client(
      queue: queue, store: store, sender: sender, popups: popups, defaults: try XCTUnwrap(UserDefaults(suiteName: #function)))
    let want = [
      ["screen_view", "HomeViewController"],
      ["screen_view", "ItemViewController"],
      ["add_to_cart", "ItemViewController"],
    ]

    queue.sync {
      client.start(userID: "")
      client.recordScreenView("HomeViewController", at: launchedAt)
      client.recordScreenView("ItemViewController", at: launchedAt.addingTimeInterval(3))
      client.record("add_to_cart", params: [:], at: launchedAt.addingTimeInterval(5))
    }

    XCTAssertEqual(store.events.map { [$0.name, $0.screenName] }, want)
  }

  func testRecordsPopupInteractionsAsEvents() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    let sender = Sender(
      queue: queue, store: store, transport: transport, visitorID: "QH4X7KD2MZB6JW3RNT5YPVLC2E", now: { self.launchedAt })
    var trackShown: ((String) -> Void)?
    let popups = PopupScheduler(
      queue: queue, now: { self.launchedAt }, load: { _, loaded in loaded(nil) },
      show: { _, _, track in trackShown = track })
    let client = Client(
      queue: queue, store: store, sender: sender, popups: popups, defaults: try XCTUnwrap(UserDefaults(suiteName: #function)))
    let want = [["popup_impression", "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"]]

    queue.sync {
      client.start(userID: "")
      client.recordScreenView("ItemViewController", at: launchedAt)
    }
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = transport.requests[0].events[0].eventID
        $0.popup = Madeleine_V1_Popup.with {
          $0.popupID = "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"
          $0.headline = "Year-end sale now on"
          $0.buttonLabel = "Shop the sale"
          $0.buttonURL = "/sale"
        }
      }]
    }
    transport.respond(HTTPResponse(status: 200, retryAfter: 0, body: try response.serializedBytes()))
    queue.sync {}
    trackShown?("popup_impression")
    queue.sync {}

    XCTAssertEqual(store.events.map { [$0.name, $0.params["popup_id"]?.stringValue ?? ""] }, want)
  }

  func testConvertsParameterValues() {
    let params: [String: Madeleine.Value] = ["item_id": "A-1001", "price": 2980, "discount": 0.1, "gift": true]
    let want: [String: Madeleine_V1_Value] = [
      "item_id": Madeleine_V1_Value.with { $0.stringValue = "A-1001" },
      "price": Madeleine_V1_Value.with { $0.intValue = 2980 },
      "discount": Madeleine_V1_Value.with { $0.doubleValue = 0.1 },
      "gift": Madeleine_V1_Value.with { $0.boolValue = true },
    ]

    let got = params.mapValues(\.message)

    XCTAssertEqual(got, want)
  }

  func testHoldsTheUserPropertiesUntilStart() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    let sender = Sender(
      queue: queue, store: store, transport: transport, visitorID: "QH4X7KD2MZB6JW3RNT5YPVLC2E", now: { self.launchedAt })
    let popups = PopupScheduler(queue: queue, load: { _, loaded in loaded(nil) }, show: { _, _, _ in })
    let client = Client(
      queue: queue, store: store, sender: sender, popups: popups, defaults: try XCTUnwrap(UserDefaults(suiteName: #function)))
    let plan = Madeleine_V1_UserProperty.with {
      $0.name = "plan"
      $0.stringValue = "free"
      $0.setAtMs = launchedAt.milliseconds
    }

    var storedBeforeStart: [Madeleine_V1_UserProperty] = []
    queue.sync {
      client.setUserProperty(plan)
      storedBeforeStart = store.userProperties
      client.start(userID: "u-1001")
    }

    XCTAssertEqual(storedBeforeStart, [])
    XCTAssertEqual(transport.requests.map(\.userProperties), [[plan]])
  }
}

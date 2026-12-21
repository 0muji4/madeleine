import XCTest

@testable import Madeleine

/// Records the request bodies, and returns the responses that the test gives, in order.
final class FakeTransport: Transport {
  private(set) var requests: [Madeleine_V1_CollectRequest] = []
  private var completions: [(HTTPResponse?) -> Void] = []

  func post(_ body: Data, completion: @escaping (HTTPResponse?) -> Void) {
    requests.append(try! Madeleine_V1_CollectRequest(serializedBytes: body))
    completions.append(completion)
  }

  /// Returns `response` to the oldest request without a response.
  func respond(_ response: HTTPResponse?) {
    completions.removeFirst()(response)
  }
}

final class SenderTests: XCTestCase {
  private let visitorID = "QH4X7KD2MZB6JW3RNT5YPVLC2E"
  private let sentAt = Date(timeIntervalSince1970: 1_797_160_920)

  func testSendsTheOldestEventsFirstOneRequestAtATime() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    var now = sentAt
    let sender = Sender(queue: queue, store: store, transport: transport, visitorID: visitorID, now: { now })
    let screenView = Madeleine_V1_Event.with {
      $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
      $0.name = "screen_view"
      $0.occurredAtMs = 1_797_160_915_000
    }
    let addToCart = Madeleine_V1_Event.with {
      $0.eventID = "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d"
      $0.name = "add_to_cart"
      $0.occurredAtMs = 1_797_160_918_000
    }
    let purchase = Madeleine_V1_Event.with {
      $0.eventID = "9f4a1c6e-8d2b-4a7f-b3e5-6c1d9a2f8e7b"
      $0.name = "purchase"
      $0.occurredAtMs = 1_797_160_920_000
    }
    let want = [[screenView, addToCart], [purchase]]
    store.append(screenView)
    store.append(addToCart)

    queue.sync {
      sender.send()
      store.append(purchase)
      sender.send()
    }
    now += 1
    transport.respond(HTTPResponse(status: 200, retryAfter: 0, body: Data()))
    queue.sync {}

    XCTAssertEqual(transport.requests.map(\.events), want)
  }

  func testDeletesTheEventsUnlessTheDeliveryServerTemporarilyRejectsThem() throws {
    let screenView = Madeleine_V1_Event.with {
      $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
      $0.name = "screen_view"
      $0.occurredAtMs = 1_797_160_915_000
    }
    let tests: [(name: String, response: HTTPResponse?, want: [Madeleine_V1_Event])] = [
      ("200", HTTPResponse(status: 200, retryAfter: 0, body: Data()), []),
      ("400", HTTPResponse(status: 400, retryAfter: 0, body: Data()), []),
      ("408", HTTPResponse(status: 408, retryAfter: 0, body: Data()), [screenView]),
      ("429", HTTPResponse(status: 429, retryAfter: 30, body: Data()), [screenView]),
      ("503", HTTPResponse(status: 503, retryAfter: 0, body: Data()), [screenView]),
      ("no response", nil, [screenView]),
    ]
    for tt in tests {
      let queue = DispatchQueue(label: #function)
      let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
      let transport = FakeTransport()
      let sender = Sender(queue: queue, store: store, transport: transport, visitorID: visitorID, now: { self.sentAt })
      store.append(screenView)

      queue.sync { sender.send() }
      transport.respond(tt.response)
      queue.sync {}

      XCTAssertEqual(store.events, tt.want, "after a response of \(tt.name)")
    }
  }

  func testSendsTheUserPropertiesUntilTheDeliveryServerAcceptsThem() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    let sender = Sender(queue: queue, store: store, transport: transport, visitorID: visitorID, now: { self.sentAt })
    let plan = Madeleine_V1_UserProperty.with {
      $0.name = "plan"
      $0.stringValue = "free"
      $0.setAtMs = 1_797_160_915_000
    }
    store.setUserProperty(plan)

    queue.sync { sender.send() }
    transport.respond(HTTPResponse(status: 503, retryAfter: 0, body: Data()))
    queue.sync {}
    let kept = store.userProperties
    queue.sync { sender.send() }
    transport.respond(HTTPResponse(status: 200, retryAfter: 0, body: Data()))
    queue.sync {}

    XCTAssertEqual(transport.requests.map(\.userProperties), [[plan], [plan]])
    XCTAssertEqual(transport.requests.map(\.events), [[], []])
    XCTAssertEqual(kept, [plan])
    XCTAssertEqual(store.userProperties, [])
  }

  func testDropsTheEventsOlderThan72Hours() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    let sender = Sender(queue: queue, store: store, transport: transport, visitorID: visitorID, now: { self.sentAt })
    let tooOld = Madeleine_V1_Event.with {
      $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
      $0.name = "screen_view"
      $0.occurredAtMs = sentAt.addingTimeInterval(-72 * 60 * 60 - 1).milliseconds
    }
    let oldest = Madeleine_V1_Event.with {
      $0.eventID = "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d"
      $0.name = "add_to_cart"
      $0.occurredAtMs = sentAt.addingTimeInterval(-72 * 60 * 60).milliseconds
    }
    store.append(tooOld)
    store.append(oldest)

    queue.sync { sender.send() }

    XCTAssertEqual(transport.requests.map(\.events), [[oldest]])
    XCTAssertEqual(store.events, [oldest])
  }

  func testSplitsTheEventsAtTheBodyLimit() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    var now = sentAt
    let sender = Sender(queue: queue, store: store, transport: transport, visitorID: visitorID, now: { now })
    let tooLarge = Madeleine_V1_Event.with {
      $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
      $0.name = "search"
      $0.params = ["query": Madeleine_V1_Value.with { $0.stringValue = String(repeating: "a", count: 70_000) }]
      $0.occurredAtMs = 1_797_160_910_000
    }
    let large = (1...3).map { i in
      Madeleine_V1_Event.with {
        $0.eventID = "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3\(i)"
        $0.name = "search"
        $0.params = ["query": Madeleine_V1_Value.with { $0.stringValue = String(repeating: "a", count: 30_000) }]
        $0.occurredAtMs = 1_797_160_915_000 + Int64(i)
      }
    }
    let want = [[large[0], large[1]], [large[2]]]
    store.append(tooLarge)
    large.forEach(store.append)

    queue.sync { sender.send() }
    now += 1
    transport.respond(HTTPResponse(status: 200, retryAfter: 0, body: Data()))
    queue.sync {}

    XCTAssertEqual(transport.requests.map(\.events), want)
  }

  func testSendsTheFieldsOtherThanTheEvents() throws {
    let queue = DispatchQueue(label: #function)
    let store = EventStore(file: try temporaryDirectory().appendingPathComponent("events"))
    let transport = FakeTransport()
    let sender = Sender(
      queue: queue, store: store, transport: transport, visitorID: visitorID,
      language: { "ja-JP" }, appVersion: "3.2.1", now: { self.sentAt })
    let screenView = Madeleine_V1_Event.with {
      $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
      $0.name = "screen_view"
      $0.occurredAtMs = 1_797_160_915_000
    }
    let want = Madeleine_V1_CollectRequest.with {
      $0.sentAtMs = 1_797_160_920_000
      $0.events = [screenView]
      $0.visitorID = "QH4X7KD2MZB6JW3RNT5YPVLC2E"
      $0.platform = .ios
      $0.language = "ja-JP"
      $0.appVersion = "3.2.1"
    }
    store.append(screenView)

    queue.sync { sender.send() }

    XCTAssertEqual(transport.requests, [want])
  }
}

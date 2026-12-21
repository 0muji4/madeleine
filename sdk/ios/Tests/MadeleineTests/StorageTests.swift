import XCTest

@testable import Madeleine

final class VisitorIDTests: XCTestCase {
  func testGenerateReturnsTheFormatOfTheDeliveryServer() {
    let alphabet = Set("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567")

    let id = VisitorID.generate()

    XCTAssertTrue(id.count == 26 && id.allSatisfy(alphabet.contains), "VisitorID.generate() = \(id)")
  }

  func testLoadReturnsTheStoredVisitorID() throws {
    let directory = try temporaryDirectory()

    let first = VisitorID.load(from: directory)
    let second = VisitorID.load(from: directory)

    XCTAssertEqual(second, first)
  }
}

final class EventStoreTests: XCTestCase {
  func testEventsRemainAfterTheAppStops() throws {
    let file = try temporaryDirectory().appendingPathComponent("events")
    let screenView = Madeleine_V1_Event.with {
      $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
      $0.name = "screen_view"
      $0.screenName = "ItemViewController"
    }
    let addToCart = Madeleine_V1_Event.with {
      $0.eventID = "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d"
      $0.name = "add_to_cart"
      $0.screenName = "ItemViewController"
    }
    let purchase = Madeleine_V1_Event.with {
      $0.eventID = "9f4a1c6e-8d2b-4a7f-b3e5-6c1d9a2f8e7b"
      $0.name = "purchase"
      $0.screenName = "CheckoutViewController"
    }
    let store = EventStore(file: file)

    store.append(screenView)
    store.append(addToCart)
    store.append(purchase)
    store.remove([addToCart.eventID])

    XCTAssertEqual(EventStore(file: file).events, [screenView, purchase])
  }

  func testUserPropertiesRemainAfterTheAppStops() throws {
    let file = try temporaryDirectory().appendingPathComponent("events")
    let free = Madeleine_V1_UserProperty.with {
      $0.name = "plan"
      $0.stringValue = "free"
      $0.setAtMs = 1_797_160_915_000
    }
    let premium = Madeleine_V1_UserProperty.with {
      $0.name = "plan"
      $0.stringValue = "premium"
      $0.setAtMs = 1_797_160_916_000
    }
    let points = Madeleine_V1_UserProperty.with {
      $0.name = "points"
      $0.numberValue = 120
      $0.setAtMs = 1_797_160_917_000
    }
    let store = EventStore(file: file)

    store.setUserProperty(free)
    store.setUserProperty(points)
    store.setUserProperty(premium)
    store.removeUserProperties([free, points])

    XCTAssertEqual(EventStore(file: file).userProperties, [premium])
  }

  func testKeepsTheEventsBeforeAnEventCutOff() throws {
    let file = try temporaryDirectory().appendingPathComponent("events")
    let screenView = Madeleine_V1_Event.with {
      $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
      $0.name = "screen_view"
      $0.screenName = "ItemViewController"
    }
    EventStore(file: file).append(screenView)
    // A length of 10 bytes followed by only 2 bytes, as when the app stops while it appends an event.
    let handle = try FileHandle(forWritingTo: file)
    try handle.seekToEnd()
    try handle.write(contentsOf: Data([10, 0x0a, 0x24]))
    try handle.close()

    let store = EventStore(file: file)

    XCTAssertEqual(store.events, [screenView])
  }
}

/// Returns a new empty directory for a test.
func temporaryDirectory() throws -> URL {
  let directory = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
  try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
  return directory
}

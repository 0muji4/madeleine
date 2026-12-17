import XCTest

@testable import Madeleine

final class PopupSchedulerTests: XCTestCase {
  private let viewedAt = Date(timeIntervalSince1970: 1_797_160_920)
  private let sale = Madeleine_V1_Popup.with {
    $0.popupID = "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"
    $0.headline = "Year-end sale now on"
    $0.buttonLabel = "Shop the sale"
    $0.buttonURL = "/sale"
  }
  private let coupon = Madeleine_V1_Popup.with {
    $0.popupID = "7a1f3c5e-9b2d-4e6f-8a0c-1d3e5f7a9b2c"
    $0.headline = "A coupon for your cart"
    $0.buttonLabel = "Use the coupon"
    $0.buttonURL = "myapp://cart"
  }

  func testShowsAPopupWhenItsDelayHasPassedSinceTheEvent() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(queue: queue, now: { self.viewedAt.addingTimeInterval(5) }) { popup, _ in
      shown.append(popup)
    }
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = sale
        $0.delayMs = 5000
      }]
    }

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.receive(response)
    }

    XCTAssertEqual(shown, [sale])
  }

  func testDiscardsThePopupsOfThePreviousScreen() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(queue: queue, now: { self.viewedAt.addingTimeInterval(5) }) { popup, _ in
      shown.append(popup)
    }
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = sale
        $0.delayMs = 5000
      }]
    }

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", at: viewedAt.addingTimeInterval(2))
      scheduler.receive(response)
    }

    XCTAssertEqual(shown, [])
  }

  func testShowsOnePopupOnAScreen() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(queue: queue, now: { self.viewedAt.addingTimeInterval(5) }) { popup, _ in
      shown.append(popup)
    }
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [
        Madeleine_V1_PopupDecision.with {
          $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
          $0.popup = sale
          $0.delayMs = 5000
        },
        Madeleine_V1_PopupDecision.with {
          $0.eventID = "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d"
          $0.popup = coupon
        },
      ]
    }

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.eventOccurred(id: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", at: viewedAt.addingTimeInterval(3))
      scheduler.receive(response)
    }

    XCTAssertEqual(shown, [sale])
  }

  func testDoesNotShowAShownPopupAgain() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(queue: queue, now: { self.viewedAt.addingTimeInterval(15) }) { popup, _ in
      shown.append(popup)
    }
    let first = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = sale
        $0.delayMs = 5000
      }]
    }
    // The delivery server has not recorded the popup_impression yet, so it decides the same popup for the next screen.
    let second = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d"
        $0.popup = sale
        $0.delayMs = 5000
      }]
    }

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.receive(first)
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", at: viewedAt.addingTimeInterval(10))
      scheduler.receive(second)
    }

    XCTAssertEqual(shown, [sale])
  }

  func testMeasuresAHeldOutPopupWithoutShowingIt() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    var tracked: [[String]] = []
    let scheduler = PopupScheduler(queue: queue, now: { self.viewedAt.addingTimeInterval(5) }) { popup, _ in
      shown.append(popup)
    }
    scheduler.track = { name, popupID in tracked.append([name, popupID]) }
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = Madeleine_V1_Popup.with { $0.popupID = "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21" }
        $0.delayMs = 5000
        $0.holdout = true
      }]
    }

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.receive(response)
    }

    XCTAssertEqual(shown, [])
    XCTAssertEqual(tracked, [["popup_holdout", "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"]])
  }
}

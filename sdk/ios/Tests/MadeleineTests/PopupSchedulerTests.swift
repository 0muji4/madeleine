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
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loaded(nil) },
      show: { popup, _, _ in shown.append(popup) })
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
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loaded(nil) },
      show: { popup, _, _ in shown.append(popup) })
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
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loaded(nil) },
      show: { popup, _, _ in shown.append(popup) })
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
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(15) }, load: { _, loaded in loaded(nil) },
      show: { popup, _, _ in shown.append(popup) })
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

  func testLeavesAShownPopupToTheDeliveryServerAfter24Hours() {
    let shownAt = viewedAt.addingTimeInterval(5)
    let tests: [(name: String, elapsed: TimeInterval, want: [Madeleine_V1_Popup])] = [
      (name: "a second before 24 hours", elapsed: 24 * 60 * 60 - 1, want: [sale]),
      (name: "exactly 24 hours", elapsed: 24 * 60 * 60, want: [sale, sale]),
    ]
    for tt in tests {
      let queue = DispatchQueue(label: #function)
      var clock = shownAt
      var shown: [Madeleine_V1_Popup] = []
      let scheduler = PopupScheduler(
        queue: queue, now: { clock }, load: { _, loaded in loaded(nil) },
        show: { popup, _, _ in shown.append(popup) })
      let first = Madeleine_V1_CollectResponse.with {
        $0.decisions = [Madeleine_V1_PopupDecision.with {
          $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
          $0.popup = sale
          $0.delayMs = 5000
        }]
      }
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
        clock = shownAt.addingTimeInterval(tt.elapsed)
        scheduler.screenChanged()
        scheduler.eventOccurred(id: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", at: clock.addingTimeInterval(-5))
        scheduler.receive(second)
      }

      XCTAssertEqual(shown, tt.want, tt.name)
    }
  }

  func testMeasuresAHeldOutPopupWithoutShowingIt() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    var tracked: [[String]] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loaded(nil) },
      show: { popup, _, _ in shown.append(popup) })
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

  func testShowsAPopupWithItsImageWhenTheImageHasLoaded() {
    let queue = DispatchQueue(label: #function)
    let banner = Madeleine_V1_Popup.with {
      $0.popupID = "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"
      $0.headline = "Year-end sale now on"
      $0.imageURL = "/madeleine/images/9f2c4e7a1b3d5f8e0a6c2b4d7e9f1a3c5b7d9e2f4a6c8b0d1e3f5a7c9b2d4e6f"
      $0.buttonLabel = "Shop the sale"
      $0.buttonURL = "/sale"
    }
    let png = Data([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A])
    var loading: ((Data?) -> Void)?
    var shown: [Madeleine_V1_Popup] = []
    var shownImages: [Data?] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loading = loaded },
      show: { popup, image, _ in
        shown.append(popup)
        shownImages.append(image)
      })
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = banner
        $0.delayMs = 5000
      }]
    }

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.receive(response)
      loading?(png)
    }

    XCTAssertEqual(shown, [banner])
    XCTAssertEqual(shownImages, [png])
  }

  func testDiscardsAPopupWhoseScreenChangedWhileItsImageLoads() {
    let queue = DispatchQueue(label: #function)
    var loading: ((Data?) -> Void)?
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loading = loaded },
      show: { popup, _, _ in shown.append(popup) })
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
      scheduler.screenChanged()
      loading?(nil)
    }

    XCTAssertEqual(shown, [])
  }

  func testLoadsTheImageOfAHeldOutPopupAndMeasuresItOnlyOnItsScreen() {
    let queue = DispatchQueue(label: #function)
    var requested: [String] = []
    var loading: ((Data?) -> Void)?
    var tracked: [[String]] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) },
      load: { popup, loaded in
        requested.append(popup.popupID)
        loading = loaded
      },
      show: { _, _, _ in })
    scheduler.track = { name, popupID in tracked.append([name, popupID]) }
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = sale
        $0.delayMs = 5000
        $0.holdout = true
      }]
    }

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.receive(response)
      scheduler.screenChanged()
      loading?(nil)
    }

    XCTAssertEqual(requested, ["0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"])
    XCTAssertEqual(tracked, [])
  }

  func testDoesNotShowAPopupBeforeItsDelayHasPassed() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(2) }, load: { _, loaded in loaded(nil) },
      show: { popup, _, _ in shown.append(popup) })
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

    XCTAssertEqual(shown, [])
  }

  func testWaitsForTheImageAfterTheDelayHasPassed() {
    let queue = DispatchQueue(label: #function)
    var loading: ((Data?) -> Void)?
    var shown: [Madeleine_V1_Popup] = []
    var shownBeforeTheImage: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(4.95) }, load: { _, loaded in loading = loaded },
      show: { popup, _, _ in shown.append(popup) })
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
    // Let the remaining 50 ms of the delay pass.
    Thread.sleep(forTimeInterval: 0.2)
    queue.sync {
      shownBeforeTheImage = shown
      loading?(nil)
    }

    XCTAssertEqual(shownBeforeTheImage, [])
    XCTAssertEqual(shown, [sale])
  }

  func testDiscardsThePopupWaitingForItsImageWhenTheSuppressionStarts() {
    let queue = DispatchQueue(label: #function)
    var loading: ((Data?) -> Void)?
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loading = loaded },
      show: { popup, _, _ in shown.append(popup) })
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
      scheduler.startSuppression("checkout_sheet")
      scheduler.endSuppression("checkout_sheet")
      loading?(nil)
    }

    XCTAssertEqual(shown, [])
  }

  func testShowsAPopupDiscardedDuringTheSuppressionOnTheNextScreen() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(15) }, load: { _, loaded in loaded(nil) },
      show: { popup, _, _ in shown.append(popup) })
    let first = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = sale
        $0.delayMs = 5000
      }]
    }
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
      scheduler.startSuppression("checkout_sheet")
      scheduler.receive(first)
      scheduler.endSuppression("checkout_sheet")
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", at: viewedAt.addingTimeInterval(10))
      scheduler.receive(second)
    }

    XCTAssertEqual(shown, [sale])
  }

  func testMeasuresNoHeldOutPopupThatArrivesDuringTheSuppression() {
    let queue = DispatchQueue(label: #function)
    var tracked: [[String]] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loaded(nil) },
      show: { _, _, _ in })
    scheduler.track = { name, popupID in tracked.append([name, popupID]) }
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = sale
        $0.delayMs = 5000
        $0.holdout = true
      }]
    }

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.startSuppression("checkout_sheet")
      scheduler.receive(response)
    }

    XCTAssertEqual(tracked, [])
  }

  func testShowsAPopupWhenNoIdentifierThatSuppressesPopupsRemains() {
    let tests: [(name: String, starts: [String], ends: [String], want: [Madeleine_V1_Popup])] = [
      (
        name: "another identifier remains",
        starts: ["tie_up_page", "checkout_sheet"], ends: ["checkout_sheet"], want: []
      ),
      (
        name: "the suppression started twice with one identifier is ended once",
        starts: ["checkout_sheet", "checkout_sheet"], ends: ["checkout_sheet"], want: [sale]
      ),
    ]
    for tt in tests {
      let queue = DispatchQueue(label: #function)
      var shown: [Madeleine_V1_Popup] = []
      let scheduler = PopupScheduler(
        queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loaded(nil) },
        show: { popup, _, _ in shown.append(popup) })
      let response = Madeleine_V1_CollectResponse.with {
        $0.decisions = [Madeleine_V1_PopupDecision.with {
          $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
          $0.popup = sale
          $0.delayMs = 5000
        }]
      }

      queue.sync {
        for id in tt.starts {
          scheduler.startSuppression(id)
        }
        for id in tt.ends {
          scheduler.endSuppression(id)
        }
        scheduler.screenChanged()
        scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
        scheduler.receive(response)
      }

      XCTAssertEqual(shown, tt.want, tt.name)
    }
  }

  func testKeepsSuppressingPopupsOnTheNextScreen() {
    let queue = DispatchQueue(label: #function)
    var shown: [Madeleine_V1_Popup] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, loaded in loaded(nil) },
      show: { popup, _, _ in shown.append(popup) })
    let response = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = sale
        $0.delayMs = 5000
      }]
    }

    queue.sync {
      scheduler.startSuppression("checkout_sheet")
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.receive(response)
    }

    XCTAssertEqual(shown, [])
  }

  func testLogsTheIdentifiersThatSuppressPopupsWhenItDiscardsAPopup() {
    let queue = DispatchQueue(label: #function)
    var logged: [String] = []
    let scheduler = PopupScheduler(
      queue: queue, now: { self.viewedAt.addingTimeInterval(5) }, load: { _, _ in },
      show: { _, _, _ in })
    scheduler.log = { message in logged.append(message) }
    let first = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c"
        $0.popup = sale
        $0.delayMs = 5000
      }]
    }
    let second = Madeleine_V1_CollectResponse.with {
      $0.decisions = [Madeleine_V1_PopupDecision.with {
        $0.eventID = "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d"
        $0.popup = coupon
      }]
    }
    let want = [
      "discarded the popup 0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21 because popups are suppressed for tie_up_page",
      "discarded the popup 7a1f3c5e-9b2d-4e6f-8a0c-1d3e5f7a9b2c because popups are suppressed for checkout_sheet, tie_up_page",
    ]

    queue.sync {
      scheduler.screenChanged()
      scheduler.eventOccurred(id: "0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", at: viewedAt)
      scheduler.eventOccurred(id: "5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", at: viewedAt.addingTimeInterval(3))
      scheduler.receive(first)
      scheduler.startSuppression("tie_up_page")
      scheduler.startSuppression("checkout_sheet")
      scheduler.receive(second)
    }

    XCTAssertEqual(logged, want)
  }
}

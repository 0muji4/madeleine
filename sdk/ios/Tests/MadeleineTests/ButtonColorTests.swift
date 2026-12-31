import XCTest

@testable import Madeleine

final class ButtonColorTests: XCTestCase {
  func testColorOfHexadecimalDigits() {
    XCTAssertEqual(ButtonColor("#1f3a93"), ButtonColor(red: 31 / 255, green: 58 / 255, blue: 147 / 255))
  }

  func testNoColorOfAnEmptyString() {
    XCTAssertNil(ButtonColor(""))
  }

  func testLabelColorHasTheHigherContrastRatio() {
    let want: [String: ButtonColor] = [
      "#c8352b": .white,
      "#1f3a93": .white,
      "#000000": .white,
      // The contrast ratios of these grays with white and with black are the closest to each other.
      "#757575": .white,
      "#767676": .black,
      "#ffd400": .black,
      "#ffffff": .black,
    ]

    for (color, label) in want {
      XCTAssertEqual(ButtonColor(color)?.labelColor, label, "label color on \(color)")
    }
  }
}

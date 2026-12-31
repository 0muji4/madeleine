import Foundation

/// The color of a button or of its label: an opaque sRGB color whose components are from 0 to 1.
struct ButtonColor: Equatable {
  static let white = ButtonColor(red: 1, green: 1, blue: 1)
  static let black = ButtonColor(red: 0, green: 0, blue: 0)

  let red: Double
  let green: Double
  let blue: Double

  init(red: Double, green: Double, blue: Double) {
    self.red = red
    self.green = green
    self.blue = blue
  }

  /// Returns the color of `value`, which is # followed by 6 hexadecimal digits, or nil if `value` is empty.
  init?(_ value: String) {
    guard let rgb = UInt32(value.dropFirst(), radix: 16) else {
      return nil
    }
    self.init(
      red: Double(rgb >> 16 & 0xff) / 255, green: Double(rgb >> 8 & 0xff) / 255, blue: Double(rgb & 0xff) / 255
    )
  }

  /// The color of the label of a button with this color: white or black, whichever has the higher contrast ratio of WCAG 2.2.
  var labelColor: ButtonColor {
    let luminance = 0.2126 * linear(red) + 0.7152 * linear(green) + 0.0722 * linear(blue)
    let contrastWithWhite = 1.05 / (luminance + 0.05)
    let contrastWithBlack = (luminance + 0.05) / 0.05
    return contrastWithWhite >= contrastWithBlack ? .white : .black
  }

  private func linear(_ component: Double) -> Double {
    component <= 0.04045 ? component / 12.92 : pow((component + 0.055) / 1.055, 2.4)
  }
}

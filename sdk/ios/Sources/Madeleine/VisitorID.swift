import Foundation

/// The ID that identifies one installation of the app.
enum VisitorID {
  /// The characters of the visitor IDs that the delivery server issues: uppercase letters and the digits 2 to 7.
  private static let alphabet = Array("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567")

  /// Returns a new visitor ID of 26 random characters, in the same format as the delivery server's.
  static func generate() -> String {
    String((0..<26).map { _ in alphabet.randomElement()! })
  }

  /// Returns the visitor ID stored in `directory`. If there is none, it stores a new one first.
  static func load(from directory: URL) -> String {
    let file = directory.appendingPathComponent("visitor_id")
    if let id = try? String(contentsOf: file, encoding: .utf8) {
      return id
    }
    let id = generate()
    try? id.write(to: file, atomically: true, encoding: .utf8)
    return id
  }
}

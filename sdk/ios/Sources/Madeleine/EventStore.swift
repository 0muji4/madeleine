import Foundation
import SwiftProtobuf

/// Keeps the events and the user properties not yet sent, each in a file, so that they remain after the app stops.
///
/// The files hold the messages as length-delimited messages. Use it only on one dispatch queue.
final class EventStore {
  /// The events in order of occurrence.
  private(set) var events: [Madeleine_V1_Event]
  /// The user properties in order of setting, at most one for each name.
  private(set) var userProperties: [Madeleine_V1_UserProperty]
  private let file: URL
  private let userPropertiesFile: URL

  /// Reads the events from `file`, and the user properties from the file user_properties next to it.
  init(file: URL) {
    self.file = file
    userPropertiesFile = file.deletingLastPathComponent().appendingPathComponent("user_properties")
    events = readMessages(from: file)
    userProperties = readMessages(from: userPropertiesFile)
  }

  /// Adds an event to the end of the file.
  func append(_ event: Madeleine_V1_Event) {
    events.append(event)
    guard let stream = OutputStream(url: file, append: true) else {
      return
    }
    stream.open()
    defer { stream.close() }
    try? BinaryDelimited.serialize(message: event, to: stream)
  }

  /// Removes the events whose IDs are in `ids`, and rewrites the file with the rest.
  func remove(_ ids: Set<String>) {
    guard !ids.isEmpty else {
      return
    }
    events.removeAll { ids.contains($0.eventID) }
    writeMessages(events, to: file)
  }

  /// Adds `property`, and removes the property of the same name, whose value the delivery server would overwrite.
  func setUserProperty(_ property: Madeleine_V1_UserProperty) {
    userProperties.removeAll { $0.name == property.name }
    userProperties.append(property)
    writeMessages(userProperties, to: userPropertiesFile)
  }

  /// Removes the user properties in `sent`. A property set again after it was sent remains.
  func removeUserProperties(_ sent: [Madeleine_V1_UserProperty]) {
    guard !sent.isEmpty else {
      return
    }
    userProperties.removeAll { sent.contains($0) }
    writeMessages(userProperties, to: userPropertiesFile)
  }
}

/// Reads the length-delimited messages in `file`.
/// If the app stopped while it appended a message, the last message is cut off, so it returns the messages read up to it.
private func readMessages<M: Message>(from file: URL) -> [M] {
  guard let stream = InputStream(url: file) else {
    return []
  }
  stream.open()
  defer { stream.close() }
  var messages: [M] = []
  while let message = try? BinaryDelimited.parse(messageType: M.self, from: stream) {
    messages.append(message)
  }
  return messages
}

/// Replaces `file` at once with `messages`, so that the messages remain even if the app stops while it writes.
private func writeMessages<M: Message>(_ messages: [M], to file: URL) {
  let stream = OutputStream.toMemory()
  stream.open()
  for message in messages {
    try? BinaryDelimited.serialize(message: message, to: stream)
  }
  let data = stream.property(forKey: .dataWrittenToMemoryStreamKey) as? Data ?? Data()
  stream.close()
  try? data.write(to: file, options: .atomic)
}

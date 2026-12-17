import Foundation
import SwiftProtobuf

/// Keeps the events not yet sent, in order of occurrence, in a file, so that they remain after the app stops.
///
/// The file holds the events as length-delimited messages. Use it only on one dispatch queue.
final class EventStore {
  private(set) var events: [Madeleine_V1_Event]
  private let file: URL

  init(file: URL) {
    self.file = file
    events = []
    guard let stream = InputStream(url: file) else {
      return
    }
    stream.open()
    defer { stream.close() }
    // If the app stopped while it appended an event, the last message is cut off, so keep the events read up to it.
    while let event = try? BinaryDelimited.parse(messageType: Madeleine_V1_Event.self, from: stream) {
      events.append(event)
    }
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
    let stream = OutputStream.toMemory()
    stream.open()
    for event in events {
      try? BinaryDelimited.serialize(message: event, to: stream)
    }
    let data = stream.property(forKey: .dataWrittenToMemoryStreamKey) as? Data ?? Data()
    stream.close()
    // Replace the file at once, so that the events remain even if the app stops while it writes.
    try? data.write(to: file, options: .atomic)
  }
}

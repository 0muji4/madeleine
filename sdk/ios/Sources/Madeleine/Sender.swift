import Foundation
import SwiftProtobuf

/// The response of the delivery server to a request.
struct HTTPResponse {
  let status: Int
  /// The seconds of the Retry-After header, or 0 if the header is missing or not in seconds.
  let retryAfter: TimeInterval
  let body: Data
}

/// Sends a request body to the delivery server.
protocol Transport {
  /// Calls `completion` with the response, or with nil if no response returned.
  func post(_ body: Data, completion: @escaping (HTTPResponse?) -> Void)
}

/// Sends the events and the user properties in an `EventStore` to the delivery server, the oldest events first and one request at a time.
///
/// Call its methods only on `queue`.
final class Sender {
  /// The time that an event waits to be sent together with the events that occur after it.
  static let batchDelay: TimeInterval = 1
  /// The delivery server limits the number of requests per minute for each visitor ID, so space out the requests.
  static let minSendInterval: TimeInterval = 0.5
  /// The SDK stops resending an event 72 hours after it occurred.
  static let maxEventAge: TimeInterval = 72 * 60 * 60
  /// The delivery server rejects request bodies larger than 64 KiB.
  static let maxBodyBytes = 64 * 1024
  /// The bytes of sent_at_ms (a tag and at most 10 bytes of varint), visitor_id (a tag, a length and 26 characters) and platform (a tag and a value).
  static let fixedRequestBytes = 11 + 28 + 2
  static let firstRetryDelay: TimeInterval = 1
  static let maxRetryDelay: TimeInterval = 60

  private let queue: DispatchQueue
  private let store: EventStore
  private let transport: Transport
  private let visitorID: String
  /// Returns the language tag of the language that the user prefers most.
  private let language: () -> String
  private let appVersion: String
  private let now: () -> Date
  /// Receives the `CollectResponse` of each request whose events the delivery server accepted.
  var onResponse: (Madeleine_V1_CollectResponse) -> Void = { _ in }

  private var sending = false
  private var failures = 0
  private var timer: DispatchWorkItem?
  private var lastSentAt = Date.distantPast
  private var whenDone: [() -> Void] = []

  init(
    queue: DispatchQueue,
    store: EventStore,
    transport: Transport,
    visitorID: String,
    language: @escaping () -> String = { Locale.preferredLanguages.first ?? "" },
    appVersion: String = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "",
    now: @escaping () -> Date = { Date() }
  ) {
    self.queue = queue
    self.store = store
    self.transport = transport
    self.visitorID = visitorID
    self.language = language
    self.appVersion = appVersion
    self.now = now
  }

  /// Sends the stored events together with the events that occur within 1 second.
  func sendSoon() {
    guard timer == nil else {
      return
    }
    schedule(after: Self.batchDelay)
  }

  /// Sends the stored events as soon as 0.5 seconds have passed since the previous request.
  func sendWithoutWaiting() {
    // Keep the retry interval, so that the SDK does not send a request for each event while the delivery server is down.
    if failures > 0 {
      sendSoon()
      return
    }
    sendAfterInterval()
  }

  /// Sends all the stored events, and calls `done` when no events are left or a request fails.
  func sendAll(then done: @escaping () -> Void) {
    whenDone.append(done)
    send()
  }

  /// Sends at once the stored user properties and the oldest stored events that fit in one request, unless a request is in flight.
  /// It deletes without sending the events older than 72 hours and the events that exceed the body limit by themselves.
  func send() {
    timer?.cancel()
    timer = nil
    // The delivery server divides the user ID periods by the order of occurrence, so send the next events after the response.
    guard !sending else {
      return
    }

    let language = self.language()
    let properties = store.userProperties
    let requestBytes =
      Self.fixedRequestBytes + stringFieldBytes(language) + stringFieldBytes(appVersion)
      + properties.reduce(0) { $0 + fieldBytes($1) }
    let oldest = now().addingTimeInterval(-Self.maxEventAge)
    var dropped = Set<String>()
    var batch: [Madeleine_V1_Event] = []
    var bodyBytes = 0
    for event in store.events {
      if Date(milliseconds: event.occurredAtMs) < oldest {
        dropped.insert(event.eventID)
        continue
      }
      let bytes = fieldBytes(event)
      if requestBytes + bytes > Self.maxBodyBytes {
        dropped.insert(event.eventID)
        continue
      }
      if requestBytes + bodyBytes + bytes > Self.maxBodyBytes {
        break
      }
      batch.append(event)
      bodyBytes += bytes
    }
    store.remove(dropped)
    if batch.isEmpty && properties.isEmpty {
      finish()
      return
    }
    post(batch, properties: properties, language: language)
  }

  private func post(_ batch: [Madeleine_V1_Event], properties: [Madeleine_V1_UserProperty], language: String) {
    var request = Madeleine_V1_CollectRequest()
    request.sentAtMs = now().milliseconds
    request.events = batch
    request.visitorID = visitorID
    request.platform = .ios
    // The delivery server matches them with the languages and the app versions of popups.
    request.language = language
    request.appVersion = appVersion
    request.userProperties = properties
    // Proto3 messages have no required fields, so serializing them does not fail.
    let body: Data = try! request.serializedBytes()
    sending = true
    lastSentAt = now()
    transport.post(body) { response in
      self.queue.async { self.received(response, for: batch, properties: properties) }
    }
  }

  private func received(_ response: HTTPResponse?, for batch: [Madeleine_V1_Event], properties: [Madeleine_V1_UserProperty]) {
    sending = false
    // If no response returned, it is unknown whether the request reached the delivery server, so retry.
    guard let response, !isRetryable(response.status) else {
      retry(after: response?.retryAfter ?? 0)
      finish()
      return
    }
    // Events that got a 2xx response were recorded. Events that got any other status would not be accepted on retry either.
    failures = 0
    store.remove(Set(batch.map(\.eventID)))
    store.removeUserProperties(properties)
    if store.events.isEmpty && store.userProperties.isEmpty {
      finish()
    } else {
      sendAfterInterval()
    }
    if (200..<300).contains(response.status),
      let collected = try? Madeleine_V1_CollectResponse(serializedBytes: response.body)
    {
      onResponse(collected)
    }
  }

  /// Sends at once if 0.5 seconds have passed since the previous request, or when 0.5 seconds have passed otherwise.
  private func sendAfterInterval() {
    // Even if the clock goes back, wait no longer than 0.5 seconds.
    let wait = min(lastSentAt.addingTimeInterval(Self.minSendInterval).timeIntervalSince(now()), Self.minSendInterval)
    if wait <= 0 {
      send()
      return
    }
    schedule(after: wait)
  }

  /// Retries the stored events at intervals that grow as failures continue.
  private func retry(after retryAfter: TimeInterval) {
    failures += 1
    // Make the interval a random time up to the cap (full jitter), so that the retries of the apps that failed while the delivery server was down do not concentrate at the same time.
    let cap = min(Self.maxRetryDelay, Self.firstRetryDelay * pow(2, Double(failures - 1)))
    schedule(after: max(Double.random(in: 0...cap), retryAfter))
  }

  private func schedule(after delay: TimeInterval) {
    timer?.cancel()
    let item = DispatchWorkItem { [weak self] in self?.sendAfterInterval() }
    timer = item
    queue.asyncAfter(deadline: .now() + delay, execute: item)
  }

  private func finish() {
    let done = whenDone
    whenDone = []
    done.forEach { $0() }
  }
}

/// The number of bytes that adding one event or user property to a `CollectRequest` adds.
private func fieldBytes(_ message: some Message) -> Int {
  let length = (try! message.serializedBytes() as Data).count
  return 1 + varintBytes(length) + length
}

/// The number of bytes of a string field of a `CollectRequest`. An empty string is not serialized.
private func stringFieldBytes(_ value: String) -> Int {
  let length = value.utf8.count
  return length == 0 ? 0 : 1 + varintBytes(length) + length
}

private func varintBytes(_ value: Int) -> Int {
  var bytes = 1
  var rest = value >> 7
  while rest > 0 {
    bytes += 1
    rest >>= 7
  }
  return bytes
}

/// Reports whether the status code means that the request was temporarily not accepted.
private func isRetryable(_ status: Int) -> Bool {
  status == 408 || status == 429 || status >= 500
}

extension Date {
  init(milliseconds: Int64) {
    self.init(timeIntervalSince1970: TimeInterval(milliseconds) / 1000)
  }

  /// The Unix time in milliseconds.
  var milliseconds: Int64 {
    Int64((timeIntervalSince1970 * 1000).rounded())
  }
}

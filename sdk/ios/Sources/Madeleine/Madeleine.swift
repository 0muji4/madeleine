import Foundation
import Network

#if canImport(UIKit)
  import UIKit
#endif

/// The SDK that an iOS app embeds to send users' actions to the delivery server as events, and to show the popups that the delivery server decides.
public enum Madeleine {
  /// The value of an event parameter.
  public enum Value: Equatable, ExpressibleByStringLiteral, ExpressibleByIntegerLiteral,
    ExpressibleByFloatLiteral, ExpressibleByBooleanLiteral
  {
    case string(String)
    case int(Int64)
    case double(Double)
    case bool(Bool)

    public init(stringLiteral value: String) { self = .string(value) }
    public init(integerLiteral value: Int64) { self = .int(value) }
    public init(floatLiteral value: Double) { self = .double(value) }
    public init(booleanLiteral value: Bool) { self = .bool(value) }
  }

  /// The value of a user property.
  public enum UserPropertyValue: Equatable, ExpressibleByStringLiteral, ExpressibleByIntegerLiteral,
    ExpressibleByFloatLiteral
  {
    case string(String)
    case number(Double)
    case time(Date)

    public init(stringLiteral value: String) { self = .string(value) }
    public init(integerLiteral value: Int) { self = .number(Double(value)) }
    public init(floatLiteral value: Double) { self = .number(value) }
  }

  private static var client: Client?
  private static var popups: PopupScheduler?
  private static var pathMonitor: NWPathMonitor?
  // Load images without the app's cookies.
  private static let imageSession = URLSession(configuration: .ephemeral)

  /// Prepares the SDK. Call it once on the main thread when the app launches, before its first screen appears.
  ///
  /// The SDK holds the events until the app calls `start(userID:)`.
  ///
  /// - Parameters:
  ///   - serverURL: The origin under which the delivery server receives /madeleine/, such as https://www.example.com.
  ///   - measuresScreenViews: Whether the SDK measures a screen view each time the UIViewController in front changes.
  ///     Turn it off in SwiftUI apps, and in apps where another library also replaces viewDidAppear(_:),
  ///     and call `trackScreenView(_:)` instead.
  public static func configure(serverURL: URL, measuresScreenViews: Bool = true) {
    guard client == nil else {
      return
    }
    let directory = storageDirectory()
    let queue = DispatchQueue(label: "madeleine")
    let store = EventStore(file: directory.appendingPathComponent("events"))
    let sender = Sender(
      queue: queue,
      store: store,
      transport: URLSessionTransport(serverURL: serverURL),
      visitorID: VisitorID.load(from: directory)
    )
    let popups = PopupScheduler(
      queue: queue,
      load: { popup, loaded in
        loadImage(of: popup, serverURL: serverURL) { image in queue.async { loaded(image) } }
      },
      show: { popup, image, track in
        #if canImport(UIKit)
          DispatchQueue.main.async {
            PopupViewController.present(popup, image: image, serverURL: serverURL, track: track)
          }
        #endif
      }
    )
    popups.log = { message in print("madeleine: \(message)") }
    let client = Client(queue: queue, store: store, sender: sender, popups: popups, defaults: .standard)
    self.client = client
    self.popups = popups

    // Send the events that remain from when the device was offline as soon as it connects.
    let monitor = NWPathMonitor()
    monitor.pathUpdateHandler = { path in
      if path.status == .satisfied {
        client.queue.async { client.send() }
      }
    }
    monitor.start(queue: queue)
    pathMonitor = monitor

    #if canImport(UIKit)
      NotificationCenter.default.addObserver(
        forName: UIApplication.didEnterBackgroundNotification, object: nil, queue: .main
      ) { _ in
        sendInBackground(client)
      }
      if measuresScreenViews {
        ScreenTracker.install { screenName in
          let now = Date()
          client.queue.async { client.recordScreenView(screenName, at: now) }
        }
      }
    #endif
  }

  /// Starts sending events. Call it at every launch, after the app knows whether a user is logged in.
  ///
  /// - Parameter userID: The user ID that the app assigned to the logged-in user, or nil if no one is logged in.
  ///   The delivery server uses it without verifying it, so use an ID that is hard to guess.
  public static func start(userID: String?) {
    guard let client else {
      return
    }
    client.queue.async { client.start(userID: userID ?? "") }
  }

  /// Changes the user ID attached to subsequent events. Call it when the user logs in, and with nil when the user logs out.
  public static func setUserID(_ userID: String?) {
    guard let client else {
      return
    }
    client.queue.async { client.setUserID(userID ?? "") }
  }

  /// Sets a user property, an attribute of the user such as the plan, which popups can use in their delivery conditions.
  /// Call it when the app learns or changes the attribute, such as when the user logs in or changes the plan.
  ///
  /// - Parameters:
  ///   - name: A name that starts with a letter and has up to 40 letters, digits and underscores.
  ///   - value: A string of up to 100 characters, a number or a time, or nil to clear the value. The delivery server ignores other names and values.
  public static func setUserProperty(_ name: String, _ value: UserPropertyValue?) {
    guard let client else {
      return
    }
    var property = Madeleine_V1_UserProperty()
    property.name = name
    switch value {
    case .string(let string):
      property.stringValue = string
    case .number(let number):
      property.numberValue = number
    case .time(let time):
      property.timeValueMs = time.milliseconds
    case nil:
      break
    }
    property.setAtMs = Date().milliseconds
    client.queue.async { client.setUserProperty(property) }
  }

  /// Starts suppressing popups, such as while a payment sheet is open. While any suppression continues,
  /// the SDK discards the popups that arrive and sends neither popup_impression nor popup_holdout.
  /// It can be called before `start(userID:)`, and the suppression lasts until `endPopupSuppression(_:)` is called with the same `id`
  /// or the app exits.
  ///
  /// - Parameter id: An identifier of the suppression, such as checkout_sheet. Include the name of the component,
  ///   so that another component that ends its own suppression does not end this one.
  public static func startPopupSuppression(_ id: String) {
    guard let client, let popups else {
      return
    }
    client.queue.async { popups.startSuppression(id) }
  }

  /// Ends the suppression of popups that `startPopupSuppression(_:)` started with `id`.
  public static func endPopupSuppression(_ id: String) {
    guard let client, let popups else {
      return
    }
    client.queue.async { popups.endSuppression(id) }
  }

  /// Measures a custom event. Names starting with popup_ are rejected, because the SDK uses them for popup interactions.
  public static func track(_ name: String, params: [String: Value] = [:]) {
    guard let client else {
      return
    }
    guard !name.hasPrefix("popup_") else {
      print("madeleine: the event name \(name) is reserved for popups")
      return
    }
    let now = Date()
    let converted = params.mapValues(\.message)
    client.queue.async { client.record(name, params: converted, at: now) }
  }

  /// Measures a screen view of the screen named `screenName`. Call it when a screen appears if the SDK does not measure screen views.
  public static func trackScreenView(_ screenName: String) {
    guard let client else {
      return
    }
    let now = Date()
    client.queue.async { client.recordScreenView(screenName, at: now) }
  }

  /// Requests the image of `popup` from the delivery server, and calls `loaded` with the received data,
  /// or with nil if the popup has no image or the request fails.
  private static func loadImage(of popup: Madeleine_V1_Popup, serverURL: URL, loaded: @escaping (Data?) -> Void) {
    guard !popup.imageURL.isEmpty, let imageURL = URL(string: popup.imageURL, relativeTo: serverURL) else {
      loaded(nil)
      return
    }
    imageSession.dataTask(with: imageURL) { data, _, _ in loaded(data) }.resume()
  }

  /// Returns the directory where the SDK stores the visitor ID and the events, excluded from the device's backups.
  private static func storageDirectory() -> URL {
    var directory = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
      .appendingPathComponent("Madeleine", isDirectory: true)
    try? FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
    // A visitor ID restored to a new device would be shared with the old device.
    var values = URLResourceValues()
    values.isExcludedFromBackup = true
    try? directory.setResourceValues(values)
    return directory
  }

  #if canImport(UIKit)
    /// Sends the stored events while iOS lets the app run in the background.
    private static func sendInBackground(_ client: Client) {
      var task = UIBackgroundTaskIdentifier.invalid
      let end = {
        guard task != .invalid else {
          return
        }
        UIApplication.shared.endBackgroundTask(task)
        task = .invalid
      }
      // The app is suspended about 5 seconds after it moves to the background, so ask for more time before sending.
      task = UIApplication.shared.beginBackgroundTask(withName: "madeleine.send", expirationHandler: end)
      client.queue.async {
        client.sendAll { DispatchQueue.main.async(execute: end) }
      }
    }
  #endif
}

extension Madeleine.Value {
  var message: Madeleine_V1_Value {
    var value = Madeleine_V1_Value()
    switch self {
    case .string(let string): value.stringValue = string
    case .int(let int): value.intValue = int
    case .double(let double): value.doubleValue = double
    case .bool(let bool): value.boolValue = bool
    }
    return value
  }
}

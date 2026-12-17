#if canImport(UIKit)
  import UIKit

  /// Calls back with the screen name each time the UIViewController in front changes to another instance.
  ///
  /// It replaces viewDidAppear(_:) of UIViewController, so that it learns each time a screen appears.
  enum ScreenTracker {
    private static var onScreen: ((String) -> Void)?
    // Compare instances rather than class names, so that moving between two screens of the same class counts as a screen view.
    private static weak var lastScreen: UIViewController?

    /// Starts calling `onScreen` on the main thread. Call it once, on the main thread.
    static func install(_ onScreen: @escaping (String) -> Void) {
      guard self.onScreen == nil,
        let original = class_getInstanceMethod(
          UIViewController.self, #selector(UIViewController.viewDidAppear(_:))),
        let replacement = class_getInstanceMethod(
          UIViewController.self, #selector(UIViewController.madeleine_viewDidAppear(_:)))
      else {
        return
      }
      self.onScreen = onScreen
      method_exchangeImplementations(original, replacement)
    }

    fileprivate static func viewDidAppear() {
      guard let screen = frontViewController(), screen !== lastScreen else {
        return
      }
      lastScreen = screen
      onScreen?(String(describing: type(of: screen)))
    }

    /// Follows, from the root of the key window, the presented modal, the top of a navigation controller
    /// and the selected tab, in this order.
    static func frontViewController() -> UIViewController? {
      let windows = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }.flatMap(\.windows)
      var screen = windows.first(where: \.isKeyWindow)?.rootViewController
      while true {
        // An alert or a popup covers the screen without changing it, so the screen behind it stays in front.
        if let presented = screen?.presentedViewController,
          !(presented is UIAlertController || presented is PopupViewController)
        {
          screen = presented
        } else if let top = (screen as? UINavigationController)?.topViewController {
          screen = top
        } else if let selected = (screen as? UITabBarController)?.selectedViewController {
          screen = selected
        } else {
          return screen
        }
      }
    }
  }

  extension UIViewController {
    // After the exchange, this name calls the original viewDidAppear(_:).
    @objc fileprivate func madeleine_viewDidAppear(_ animated: Bool) {
      madeleine_viewDidAppear(animated)
      ScreenTracker.viewDidAppear()
    }
  }
#endif

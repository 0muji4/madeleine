import UIKit
import Madeleine

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
  var window: UIWindow?

  func application(
    _ application: UIApplication,
    didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?
  ) -> Bool {
    Madeleine.configure(serverURL: URL(string: "http://localhost:8080")!)
    Madeleine.start(userID: nil)
    let window = UIWindow(frame: UIScreen.main.bounds)
    window.rootViewController = UINavigationController(rootViewController: HomeViewController())
    window.makeKeyAndVisible()
    self.window = window
    return true
  }
}

final class HomeViewController: UIViewController {
  override func viewDidLoad() {
    super.viewDidLoad()
    title = "Home"
    view.backgroundColor = .systemBackground
    let stack = UIStackView()
    stack.axis = .vertical
    stack.spacing = 16
    stack.translatesAutoresizingMaskIntoConstraints = false
    view.addSubview(stack)
    NSLayoutConstraint.activate([
      stack.centerXAnchor.constraint(equalTo: view.centerXAnchor),
      stack.centerYAnchor.constraint(equalTo: view.centerYAnchor),
    ])
    func button(_ title: String, action: @escaping () -> Void) {
      let button = UIButton(type: .system)
      button.setTitle(title, for: .normal)
      button.addAction(UIAction { _ in action() }, for: .touchUpInside)
      stack.addArrangedSubview(button)
    }
    button("Add to cart") {
      Madeleine.track("add_to_cart", params: ["item_id": "A-1001", "price": 2980])
    }
    button("Log in") { Madeleine.setUserID("demo-member-7f31c9") }
    button("Log out") { Madeleine.setUserID(nil) }
    button("Open detail") { [weak self] in
      self?.navigationController?.pushViewController(DetailViewController(), animated: true)
    }
  }
}

final class DetailViewController: UIViewController {
  override func viewDidLoad() {
    super.viewDidLoad()
    title = "Detail"
    view.backgroundColor = .systemBackground
  }
}

#if canImport(UIKit)
  import UIKit

  /// Draws the modal template of a popup over the screen in front: the headline, the body, the image, the button and the close button.
  final class PopupViewController: UIViewController {
    private static let text = UIColor(red: 0x1f / 255, green: 0x1f / 255, blue: 0x1d / 255, alpha: 1)
    private static let accent = UIColor(red: 0xc8 / 255, green: 0x35 / 255, blue: 0x2b / 255, alpha: 1)
    // Load images without the app's cookies.
    private static let imageSession = URLSession(configuration: .ephemeral)

    private let popup: Madeleine_V1_Popup
    private let image: UIImage?
    private let serverURL: URL
    private let track: (String) -> Void

    /// Loads the image of `popup` and presents the popup over the screen in front.
    /// `track` receives popup_impression, popup_click and popup_close.
    static func present(_ popup: Madeleine_V1_Popup, serverURL: URL, track: @escaping (String) -> Void) {
      guard !popup.imageURL.isEmpty, let imageURL = URL(string: popup.imageURL, relativeTo: serverURL) else {
        present(popup, image: nil, serverURL: serverURL, track: track)
        return
      }
      imageSession.dataTask(with: imageURL) { data, _, _ in
        // If the image cannot be loaded, draw the popup without it, as when it has no image.
        let image = data.flatMap(UIImage.init(data:))
        DispatchQueue.main.async {
          present(popup, image: image, serverURL: serverURL, track: track)
        }
      }.resume()
    }

    private static func present(
      _ popup: Madeleine_V1_Popup, image: UIImage?, serverURL: URL, track: @escaping (String) -> Void
    ) {
      guard let screen = ScreenTracker.frontViewController() else {
        return
      }
      let controller = PopupViewController(popup: popup, image: image, serverURL: serverURL, track: track)
      screen.present(controller, animated: true) {
        track("popup_impression")
      }
    }

    private init(popup: Madeleine_V1_Popup, image: UIImage?, serverURL: URL, track: @escaping (String) -> Void) {
      self.popup = popup
      self.image = image
      self.serverURL = serverURL
      self.track = track
      super.init(nibName: nil, bundle: nil)
      modalPresentationStyle = .overFullScreen
      modalTransitionStyle = .crossDissolve
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) {
      fatalError("init(coder:) is not supported")
    }

    override func viewDidLoad() {
      super.viewDidLoad()
      view.backgroundColor = UIColor.black.withAlphaComponent(0.5)

      let card = UIView()
      card.backgroundColor = .white
      card.layer.cornerRadius = 12
      // VoiceOver reads only the inside of the popup.
      card.accessibilityViewIsModal = true

      let stack = UIStackView()
      stack.axis = .vertical
      stack.spacing = 16

      let headline = label(popup.headline, size: 20, weight: .semibold, style: .title3)
      headline.accessibilityTraits = .header
      // Leave room for the close button at the top right.
      let headlineRow = UIView()
      headlineRow.addSubview(headline)
      headline.translatesAutoresizingMaskIntoConstraints = false
      NSLayoutConstraint.activate([
        headline.topAnchor.constraint(equalTo: headlineRow.topAnchor),
        headline.bottomAnchor.constraint(equalTo: headlineRow.bottomAnchor),
        headline.leadingAnchor.constraint(equalTo: headlineRow.leadingAnchor),
        headline.trailingAnchor.constraint(equalTo: headlineRow.trailingAnchor, constant: -40),
      ])
      stack.addArrangedSubview(headlineRow)
      stack.setCustomSpacing(12, after: headlineRow)

      if !popup.body.isEmpty {
        stack.addArrangedSubview(label(popup.body, size: 16, weight: .regular, style: .body))
      }

      if let image {
        let imageView = UIImageView(image: image)
        imageView.contentMode = .scaleAspectFit
        imageView.layer.cornerRadius = 8
        imageView.clipsToBounds = true
        imageView.heightAnchor.constraint(
          equalTo: imageView.widthAnchor, multiplier: image.size.height / image.size.width
        ).isActive = true
        stack.addArrangedSubview(imageView)
      }

      var configuration = UIButton.Configuration.filled()
      configuration.baseBackgroundColor = Self.accent
      configuration.baseForegroundColor = .white
      configuration.cornerStyle = .fixed
      configuration.background.cornerRadius = 8
      configuration.contentInsets = NSDirectionalEdgeInsets(top: 12, leading: 12, bottom: 12, trailing: 12)
      var title = AttributedString(popup.buttonLabel)
      title.font = UIFontMetrics(forTextStyle: .body).scaledFont(for: .systemFont(ofSize: 16, weight: .semibold))
      configuration.attributedTitle = title
      let button = UIButton(configuration: configuration, primaryAction: UIAction { [weak self] _ in self?.openButtonURL() })
      stack.addArrangedSubview(button)

      let close = UIButton(type: .system)
      close.setTitle("×", for: .normal)
      close.titleLabel?.font = .systemFont(ofSize: 24)
      close.tintColor = Self.text
      close.accessibilityLabel = "Close"
      close.addAction(UIAction { [weak self] _ in self?.close() }, for: .primaryActionTriggered)

      view.addSubview(card)
      card.addSubview(stack)
      card.addSubview(close)
      for subview in [card, stack, close] {
        subview.translatesAutoresizingMaskIntoConstraints = false
      }
      let fullWidth = card.widthAnchor.constraint(equalTo: view.widthAnchor, multiplier: 0.9)
      fullWidth.priority = .defaultHigh
      NSLayoutConstraint.activate([
        card.centerXAnchor.constraint(equalTo: view.centerXAnchor),
        card.centerYAnchor.constraint(equalTo: view.centerYAnchor),
        fullWidth,
        card.widthAnchor.constraint(lessThanOrEqualToConstant: 480),
        stack.topAnchor.constraint(equalTo: card.topAnchor, constant: 24),
        stack.bottomAnchor.constraint(equalTo: card.bottomAnchor, constant: -24),
        stack.leadingAnchor.constraint(equalTo: card.leadingAnchor, constant: 24),
        stack.trailingAnchor.constraint(equalTo: card.trailingAnchor, constant: -24),
        close.topAnchor.constraint(equalTo: card.topAnchor, constant: 12),
        close.trailingAnchor.constraint(equalTo: card.trailingAnchor, constant: -12),
        close.widthAnchor.constraint(equalToConstant: 32),
        close.heightAnchor.constraint(equalToConstant: 32),
      ])
    }

    private func label(_ text: String, size: CGFloat, weight: UIFont.Weight, style: UIFont.TextStyle) -> UILabel {
      let label = UILabel()
      label.text = text
      label.textColor = Self.text
      label.numberOfLines = 0
      label.font = UIFontMetrics(forTextStyle: style).scaledFont(for: .systemFont(ofSize: size, weight: weight))
      label.adjustsFontForContentSizeCategory = true
      return label
    }

    private func close() {
      dismiss(animated: true) { [track] in
        track("popup_close")
      }
    }

    /// Opens the button URL, which can be a web page or a custom URL scheme that opens a screen of the app.
    /// A path is a page of the website, so it is joined to the origin of the delivery server.
    private func openButtonURL() {
      track("popup_click")
      if let url = URL(string: popup.buttonURL, relativeTo: serverURL) {
        UIApplication.shared.open(url.absoluteURL)
      }
      dismiss(animated: true)
    }
  }
#endif

import Foundation

/// Sends request bodies to the path for apps on the delivery server with URLSession.
struct URLSessionTransport: Transport {
  private let endpoint: URL
  private let session: URLSession

  /// `serverURL` is the origin under which the delivery server receives /madeleine/, such as https://www.example.com.
  init(serverURL: URL) {
    endpoint = serverURL.appendingPathComponent("madeleine/app/v1/events")
    // Use a session of its own, so that the SDK neither reads nor writes the app's cookies.
    let configuration = URLSessionConfiguration.ephemeral
    configuration.httpCookieAcceptPolicy = .never
    configuration.httpShouldSetCookies = false
    session = URLSession(configuration: configuration)
  }

  func post(_ body: Data, completion: @escaping (HTTPResponse?) -> Void) {
    var request = URLRequest(url: endpoint)
    request.httpMethod = "POST"
    request.setValue("application/protobuf", forHTTPHeaderField: "Content-Type")
    request.httpBody = body
    session.dataTask(with: request) { data, response, _ in
      guard let response = response as? HTTPURLResponse else {
        completion(nil)
        return
      }
      let retryAfter = response.value(forHTTPHeaderField: "Retry-After").flatMap { TimeInterval($0) } ?? 0
      completion(HTTPResponse(status: response.statusCode, retryAfter: max(retryAfter, 0), body: data ?? Data()))
    }.resume()
  }
}

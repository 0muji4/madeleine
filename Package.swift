// swift-tools-version: 5.9

import PackageDescription

let package = Package(
  name: "Madeleine",
  // macOS is listed so that swift test can run the tests that do not use UIKit on a Mac.
  platforms: [.iOS(.v15), .macOS(.v12)],
  products: [
    .library(name: "Madeleine", targets: ["Madeleine"])
  ],
  dependencies: [
    // The generated code needs a runtime at least as new as the Swift plugin in buf.gen.mobile.yaml.
    .package(url: "https://github.com/apple/swift-protobuf.git", from: "1.43.0")
  ],
  targets: [
    .target(
      name: "Madeleine",
      dependencies: [.product(name: "SwiftProtobuf", package: "swift-protobuf")],
      path: "sdk/ios/Sources/Madeleine"
    ),
    .testTarget(
      name: "MadeleineTests",
      dependencies: ["Madeleine"],
      path: "sdk/ios/Tests/MadeleineTests"
    ),
  ]
)

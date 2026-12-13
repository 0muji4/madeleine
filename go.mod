module github.com/0muji4/madeleine

go 1.27.0

// 標準ライブラリの既知の脆弱性が修正されたツールチェーンでビルドする。
toolchain go1.27.5

// SDK の依存パッケージに含まれる Go のコードを、go test ./... などの対象から外す。
ignore ./sdk/web/node_modules

tool google.golang.org/protobuf/cmd/protoc-gen-go

require google.golang.org/protobuf v1.36.12

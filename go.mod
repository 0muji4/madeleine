module github.com/0muji4/madeleine

go 1.27.0

// Build with a toolchain in which the known vulnerabilities of the standard library are fixed.
toolchain go1.27.5

// Exclude the Go code in the SDK's dependencies from go test ./... and similar commands.
ignore ./sdk/web/node_modules

tool google.golang.org/protobuf/cmd/protoc-gen-go

require (
	github.com/google/go-cmp v0.7.0
	github.com/jackc/pgx/v5 v5.13.0
	github.com/oschwald/maxminddb-golang/v2 v2.10.0
	github.com/pressly/goose/v3 v3.30.2
	golang.org/x/image v0.49.0
	golang.org/x/net v0.65.0
	google.golang.org/protobuf v1.36.12
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	github.com/mfridman/interpolate v0.2.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

# efdi

`github.com/DKE-Data/isoxml-go/efdi` holds the Go types for EFDI, the
protobuf encoding of ISO 11783-10 task data and timelogs that agrirouter
carries, and JSON helpers that match IO-Tool's Java encoding. It is a separate
Go module, so the ISOXML module does not depend on protobuf.

```go
import "github.com/DKE-Data/isoxml-go/efdi"

var tlg efdi.TimeLog
err := proto.Unmarshal(data, &tlg)
b, err := efdi.MarshalJSON(&tlg)
```

## JSON

`MarshalJSON` and `UnmarshalJSON` use protojson with `EmitDefaultValues` and
`DiscardUnknown`, the equivalents of protobuf-java-util's
`includingDefaultValueFields()` and `ignoringUnknownFields()`. The output is
equal to the Java output as parsed JSON, not byte for byte: whitespace and
the spelling of doubles (`12.0` against `12`) differ. Compare parsed JSON.

## Protos

`proto/agrirouter/technicalmessagetype/efdi.proto` and `gps.proto` are
byte-for-byte copies of
[DKE-Data/agrirouter-tmt-protobuf-definitions](https://github.com/DKE-Data/agrirouter-tmt-protobuf-definitions)
(Apache License 2.0) at commit `f8bebb2b7f6c8352aee354fd916b62a5afe62236`,
directory `dotnet/agrirouter/protobuf/technicalmessagetype/`. Their proto
packages are `efdi` and `agrirouter.technicalmessagetype`. IO-Tool's copies
(`grpc-efdi.proto` and `gps.proto`) differ only in the package name,
comments and whitespace, so the wire format and the JSON are the same. The
one exception is a `google.protobuf.Any` in an `extension` field that packs an
EFDI message: its type URL names the proto package.

The generated types register under the proto names `efdi.*` and
`agrirouter.technicalmessagetype.GPSList`. A binary must not also link
another generated copy with the same names, such as a service's own
`efdi.pb.go`; protobuf-go panics on the duplicate registration.

## Generating

Run `go generate ./...` in this directory, or `make generate` from the
repository root, after changing a proto file. It runs buf and protoc-gen-go
at the versions pinned in `internal/tools/go.mod`; keep protoc-gen-go at the
same version as `google.golang.org/protobuf` in `go.mod`. CI regenerates the
code and fails when the result differs from the committed files.

## Tests and test data

The tests decode every EFDI Timelog zip in `testdata/payloads/`, re-encode it,
and compare the JSON helpers with JSON printed by protobuf-java-util.
[testdata/README.md](testdata/README.md) describes the payloads and how to run
the same checks against payloads that cannot be published here.

## Versioning

This module is released on its own, with tags `efdi/vMAJOR.MINOR.PATCH`, under
the rules in [CHANGELOG.md](../CHANGELOG.md). Once such tags exist, set
`GORELEASER_CURRENT_TAG` to the root tag when running `make gorelease`, so
goreleaser does not pick up an `efdi/` tag.

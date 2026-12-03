// Package efdi holds the Go types for EFDI, the protobuf encoding of ISO
// 11783-10 task data that agrirouter carries, and JSON helpers that match
// IO-Tool's Java encoding.
//
// The types are generated from proto/agrirouter/technicalmessagetype/efdi.proto
// and gps.proto. Regenerate them with `go generate ./...` from this directory
// after changing a proto file; CI fails when the committed code is stale.
package efdi

//go:generate go tool -modfile=internal/tools/go.mod buf generate

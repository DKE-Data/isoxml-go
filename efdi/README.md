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

## Converting between ISOXML and EFDI

The conversions match IO-Tool's Java code: `FromTaskDataSet` is
`MainIsoXmlParser.efdi`, `TimeLogSet.Export` is the EFDI download
(`timelog`, `skip` and `replaceTime`), and `WriteISOXML` is
`MainEfdiParser.isoxml`. `TimeLogSet` is the zip agrirouter and IO-Tool
exchange: a `DeviceDescription.bin` and one `TimeLog` per other `.bin`
entry.

```go
set, err := isoxml.ReadTaskDataSetZip(file, size, isoxml.WithMaxXMLBytes(256<<20))
if err != nil {
	return err
}
// Time log records store local time without a zone; name the zone.
loc, err := time.LoadLocation("Europe/Berlin")
if err != nil {
	return err
}
efdiSet, err := efdi.FromTaskDataSet(set, loc)
if err != nil {
	return err
}
from := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
moved, err := efdiSet.Export(efdi.ExportOptions{TimeLog: "TLG00001.bin", Skip: 10, ReplaceTime: &from})
if err != nil {
	return err
}
if err := moved.WriteZip(out); err != nil {
	return err
}

// And back: an EFDI zip to an ISOXML transfer set.
read, err := efdi.ReadTimeLogSetZip(file, size, efdi.WithMaxBytes(512<<20))
if err != nil {
	return err
}
return read.WriteISOXMLZip(out)
```

Java's output is reproduced exactly, including its oddities, so that a
service that replaces IO-Tool's Java backend gives its users the same
files. The doc comments of `FromTaskDataSet`, `Export` and `WriteISOXML`
list them, among them: the device process data property is not converted
to EFDI, `Skip` drops single records only together with `ReplaceTime`,
coordinates are truncated rather than rounded, and the time log length
(`TLG B`) counts values a record logs twice. `FromTaskDataSet` differs from
Java where Java's reader mistakes the type of a header value and drops
every record: it converts time logs whose header fixes the position status,
PDOP, HDOP or number of satellites. It keeps the device order of
TASKDATA.XML, which Java randomises. Where Java writes a broken set or
none, the conversions return an error.

`FromTaskDataSet` holds the converted records in memory, about 25 times
the size of the binary time log files. For sets of more than a few MB, use
the streaming functions below.

### Streaming

`StreamTaskDataSet` and `StreamTimeLogSetZip` return a `TimeLogStream`
that keeps only the device description and a description of each time
log. Its methods read the records one at a time from the transfer set or
the zip while they write the result to an `io.Writer`: `ExportZip` writes
the EFDI zip that `Export` and `WriteZip` write, and `WriteISOXMLZip` the
ISOXML zip that `WriteISOXMLZip` writes. The output is byte for byte the
same as that of the in-memory functions, and so are the errors.

```go
set, err := isoxml.ReadTaskDataSetZip(file, size, isoxml.WithMaxXMLBytes(256<<20))
if err != nil {
	return err
}
stream, err := efdi.StreamTaskDataSet(ctx, set, loc)
if err != nil {
	return err
}
if err := stream.ExportZip(ctx, out, efdi.ExportOptions{TimeLog: "TLG00001.bin"}); err != nil {
	return err // out holds part of a zip; discard it
}

// And back.
read, err := efdi.StreamTimeLogSetZip(ctx, file, size)
if err != nil {
	return err
}
return read.WriteISOXMLZip(ctx, out)
```

The peak live heap stays at a few MiB whatever the size of the time logs:
a test converts 200 MiB of binary time logs (about 600 MiB of EFDI) in
both directions and checks a bound of 16 MiB. What remains in memory is
the TASKDATA.XML of the ISOXML set, the device description and, per time
log, its value columns. Each conversion reads a time log more than once
(the first read checks it, so that the conversions fail where the in-memory
ones fail), so the set or zip must stay readable while the stream is used.
They check the context before every `RecordBatch` (1024) records, so a
cancelled conversion stops within one batch. Unlike the in-memory
functions, they write as they go: on an error, part of the output is
written. `NewTimeLogSource` makes a time log of a stream from any reader
of an encoded `TimeLog`, for callers that read EFDI zips their own way.

The EFDI protos here have the package `efdi`, IO-Tool's
`dke.data.common.proto`. Neither conversion packs an `Any`; an `Any` read
from a zip keeps its type URL, so the difference does not change the
output.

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
and compare the JSON helpers with JSON printed by protobuf-java-util. The
conversion tests compare every case of `testdata/convert/cases.json` with
the output of IO-Tool's Java code; see
[testdata/convert/README.md](testdata/convert/README.md).
[testdata/README.md](testdata/README.md) describes the payloads and how to run
the same checks against payloads that cannot be published here.

## Versioning

This module is released on its own, with tags `efdi/vMAJOR.MINOR.PATCH`, under
the rules in [CHANGELOG.md](../CHANGELOG.md). Once such tags exist, set
`GORELEASER_CURRENT_TAG` to the root tag when running `make gorelease`, so
goreleaser does not pick up an `efdi/` tag.

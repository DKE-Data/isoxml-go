# Changelog

All notable changes to this library are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Versioning

Releases are tagged `vMAJOR.MINOR.PATCH`. While the library is below 1.0:

- A release that breaks the public API or changes documented behaviour bumps
  the minor version (`v0.1.0` → `v0.2.0`) and resets the patch version.
  Breaking entries are marked **Breaking** and say how to migrate.
- Every other release, with backward-compatible additions and fixes, bumps
  the patch version (`v0.2.0` → `v0.2.1`).

Releases up to and including `v0.0.6` predate this rule and shipped
breaking changes in patch releases; see the
[GitHub releases](https://github.com/DKE-Data/isoxml-go/releases) for them.

The `efdi` sub-module, `github.com/DKE-Data/isoxml-go/efdi`, is a separate
Go module with its own releases, tagged `efdi/vMAJOR.MINOR.PATCH` under the
same rules. A `vX.Y.Z` tag releases only the root module and an
`efdi/vX.Y.Z` tag only the `efdi` module. Entries for the `efdi` module start
with **efdi:**, and its release headings name the full tag (`efdi/v0.1.0`).

Every pull request that changes the library adds a line under
`Unreleased`. The release moves those lines under the new version heading.

## Unreleased

### Added

- **efdi:** Relaxed mode for partially broken input. `Relaxed(&warnings)`
  makes `FromTaskDataSet`, `StreamTaskDataSet`, `ReadTimeLogSetZip`,
  `StreamTimeLogSetZip` and `TimeLogSet.Stream` (and the `ExportZip` and
  `WriteISOXML` of a stream made with it) convert what can be read and skip
  what the strict conversion fails on: broken records, value columns,
  dangling references, device description elements and attributes out of
  range, invalid protobuf entries, duplicate time log names (the first is
  kept) and records that cannot be moved. Each skip adds a structured
  `Warning` (kind, file, time log, record, element, error); `Warnings` keeps
  the first `Max` (default `DefaultMaxWarnings`, 100) and counts the rest.
  Input whose time logs are all unreadable fails with a `*WarningsError`
  wrapping `ErrNoReadableTimeLog`. `StreamTaskDataSet` and `FromTaskDataSet`
  take `...ReadOption`, `TimeLogSet.Stream` too (a method value of it now
  has the type `func(...ReadOption) *TimeLogStream`), and
  `TimeLogStream.SetOptions` relaxes a stream made from `NewTimeLogSource`.
  Without the option nothing changes.
- `Relaxed(&warnings)` for `ReadTaskDataSet`, `ReadTaskDataSetDir` and
  `ReadTaskDataSetZip`: an attribute value that does not parse is dropped,
  as if absent, and reported with its file, line, element and attribute,
  instead of failing the read. `Warnings` is capped as in `efdi`.

- **efdi:** Streaming conversions with bounded memory. `StreamTaskDataSet`
  (ISOXML) and `StreamTimeLogSetZip` (an EFDI zip from an `io.ReaderAt`)
  return a `TimeLogStream` that keeps the device description but not the
  records. `TimeLogStream.ExportZip` writes the EFDI zip of `Export` and
  `WriteZip`, and `WriteISOXML` and `WriteISOXMLZip` write the ISOXML
  set of the in-memory `WriteISOXML`, reading one record at a time: the
  peak live heap stays at a few MiB for 200 MiB of time logs. The output
  and the errors are the same as those of the in-memory functions. They
  take a `context.Context` and stop within `RecordBatch` records of its
  cancellation. `TimeLogSet.Stream` streams a set in memory, and
  `NewTimeLogSource` makes a time log from any reader of an encoded
  `TimeLog`. `FromTaskDataSet`, `Export` and `WriteISOXML` now run on the
  streaming code; their results are unchanged.
- CI for pull requests and `main`: `go vet`, `golangci-lint` and race-enabled
  tests.
- Real TASKDATA fixtures from seven producers under `testdata/`, with tests
  that parse them, check that marshalling keeps the parsed elements and is
  stable, resolve their companion files and parse their timelog headers.
- `ReadTaskDataSet`, `ReadTaskDataSetDir` and `ReadTaskDataSetZip` read a
  whole transfer set from an `fs.FS`, a directory or a zip. They find
  `TASKDATA.XML` ignoring case at any depth, merge the external files that
  `XFR` elements refer to, and read `LINKLIST.XML`. `WithMaxXMLBytes`
  limits the XML they read, for untrusted uploads.
- `TaskDataSet.BinaryFiles` lists the TLG and grid files of every task with
  their paths in the set, and `TaskDataSet.Open` opens them.
- `ISO11783LinkList`, `LinkGroup` and `Link` model `LINKLIST.XML`, with
  `UnmarshalLinkList`, `ReadLinkList`, `MarshalLinkList` and `LinksFor`.
- Typed elements for `AFE` (`AttachedFile`), `BSN` (`BaseStation`), `CAT`
  (`ControlAssignment`), `GAN` (`GuidanceAllocation`), `GST`
  (`GuidanceShift`), `TCC` (`TaskControllerCapabilities`) and `XFC`
  (`ExternalFileContents`), the root `lang` attribute, the ID attributes of
  `PNT`, `PLN` and `LSG`, and the accuracy and binary file attributes of
  `PNT`. Parsing no longer drops them.
- `NewXMLDecoder` decodes ISO 11783-10 XML files in ISO-8859-1,
  ISO-8859-15, windows-1252, US-ASCII and UTF-16 with a byte-order mark.
  `UnmarshalTaskData`, `ReadTaskData` and `ParseTaskData` use it, so files
  that declare one of these charsets now parse instead of failing.
- **efdi:** New module `github.com/DKE-Data/isoxml-go/efdi` with the Go types
  generated from the EFDI protos (`efdi.proto` and `gps.proto` from
  `DKE-Data/agrirouter-tmt-protobuf-definitions`), and `MarshalJSON` and
  `UnmarshalJSON` helpers whose JSON matches IO-Tool's Java encoding.
  `go generate ./...` in `efdi/` regenerates the code with pinned buf and
  protoc-gen-go; CI vets, lints and tests the module and fails when the
  generated code is stale. Its first release will be tagged `efdi/v0.1.0`.
- `Grid.DecodeCells` and `TaskDataSet.ReadGrid` decode grid files of types 1
  and 2 into `GridCells`: per cell the treatment zone and its process data
  values (`GridCell`, `GridValue`), and the cell area (`GridBounds`).
  Wrong file sizes and unknown treatment zone codes fail with
  `ErrInvalidGrid`. Unlike IO-Tool's Java code, a type 2 cell holds a value
  for every process data variable of the template zone, not only for those
  with a value of 0, and a file with missing or extra bytes is rejected
  rather than read in part.
- `Polygon.Geometry`, `LineString.Geometry` and `Point.Geometry` convert
  geometry with its attributes into `PolygonGeometry`, `LineStringGeometry`
  and `PointGeometry`. Polygon rings are closed and oriented (exterior
  counter-clockwise, holes clockwise); unusable line strings are listed in
  `PolygonGeometry.Skipped`. `Ring` has `SignedArea`, `IsCounterClockwise`,
  `Closed`, `CounterClockwise`, `Clockwise` and `Validate`.
- Binary point files (`PNT*.BIN`): `DecodeBinaryPoints`,
  `TaskDataSet.ReadBinaryPoints` (a `BinaryPointReader` for the `Geometry`
  methods), `Point.BinaryFields` with the `PointField` constants, and
  `TaskDataSet.BinaryPointFiles`, which lists them with kind
  `BinaryFileKindPoint`.
- `WithMaxBinaryBytes` limits each grid or binary point file that
  `ReadGrid` and `ReadBinaryPoints` read, for untrusted uploads.

- Rule validation: `RuleSet.ValidateTaskDataSet`, `ValidateTaskDataSetDir`,
  `ValidateTaskDataSetZip` and `ValidateXML` check TASKDATA.XML, external
  files, LINKLIST.XML and TLG headers against a rule file in the format of
  IO-Tool's `isoxml.json`: attribute types, required attributes, ranges,
  lengths, enumerations, ID and object ID references, and child element
  cardinality. Findings (`Finding`, `Rule`, `Severity`, `Location`) come in a
  stable order. `DefaultRuleSet` embeds IO-Tool's rule file, which is
  MIT-licensed (see `isoxml/rules/README.md`), and `LoadRuleSet` reads another
  one. `WithIOToolScope` limits the checks to what IO-Tool's Java validator
  reported, and `WithValidationMaxXMLBytes` limits the XML read.
- `ParseTimeLogHeader`, `NewTimeLogDecoder` and `TaskDataSet.OpenTimeLog`
  decode binary time logs (TLG). The header parser keeps which position
  values each record stores and which the header fixes. The decoder streams
  `TimeLogRecord`s (time, position, DDI and raw value of each logged value)
  through `Next` or the `Records` iterator, with bounded memory, reading
  every record by the header's layout (see Changed: earlier pseudo-versions
  resynchronised like IO-Tool's decoder).
  `TimeLogTime.Time` resolves daylight saving transitions as Java does.
  `PositionField` names the position values; `ErrInvalidTimeLogHeader`,
  `ErrReadingTimeLog` and `ErrNotTimeLog` report failures.
- `ISO11783TaskData.DescribeDataLogValue` resolves a time log value column
  to its device element, device process data (or device property) and
  device value presentation. `ValueScaling`, `ScalingOf` and
  `IdentityScaling` scale raw values to display values.
- `DDILookup`, `DDILookupFunc`, `DDIDefinition` and `ResolveDDI` describe
  DDIs through a data dictionary the caller supplies; the library ships no
  dictionary data. `ParseDDI` parses DDI attributes and returns
  `ErrInvalidDDI`; `DDIProprietaryFirst`, `DDIProprietaryLast` and
  `DDIReserved` name the DDIs that resolve without a dictionary.
- A synthetic fixture with two damaged time logs, and golden records from
  IO-Tool's Java decoder for it and for the Kverneland time log.
- Writing transfer sets. `SetWriter` (`NewZipSetWriter`, `NewDirSetWriter`)
  writes TASKDATA.XML (`WriteTaskData`), LINKLIST.XML (`WriteLinkList`),
  time logs (`CreateTimeLog`), grids (`WriteGrid`) and any other file
  (`Create`) into a zip or a directory. `TaskDataSet.Write`, `WriteZip` and
  `WriteDir` write a set that was read: TASKDATA.XML with the external
  files merged in, LINKLIST.XML, and the time log, grid, binary point and
  attached files copied unchanged. `ErrWritingFile`, `ErrInvalidFileName`
  and `ErrFileOpen` report failures.
- `MarshalTimeLogHeader` writes a TLG header and `NewTimeLogEncoder` writes
  binary time log records (`TimeLogEncoder`), the inverse of
  `ParseTimeLogHeader` and `TimeLogDecoder`. `TimeLogTimeOf` converts a
  `time.Time` to a record time, and `TruncateTimeLogDegrees` cuts a
  coordinate as IO-Tool's Java writer stores it (the encoder rounds).
  `ErrInvalidTimeLogRecord` and
  `ErrTimeOutOfRange` report failures.
- `Grid.NewCells`, `GridCells.SetTreatmentZone`, `GridCells.SetValues` and
  `GridCells.WriteTo` build and write grid files of types 1 and 2.
- `IDAllocator` (`NewIDAllocator`) allocates object IDs in the ISO 11783-10
  format, positive for a farm management system and negative for a task
  controller, and binary file names such as `TLG00001`, unique within a
  set: `Next`, `NextFilename`, `Reserve`, `ReserveFilename`, `ReserveAll`
  and `AssignIDs`, which fills every missing required ID and time log and
  grid file name in document order. A set built from scratch is numbered
  as IO-Tool's Java writer numbers it. `ParseID` splits an ID;
  `Device.NextObjectID` allocates object IDs inside a device description.
  `ErrInvalidID` and `ErrNoFreeID` report failures.
- `CanonicalXML` returns a canonical form of an ISO 11783-10 XML file for
  comparing files by content: charset, formatting, attribute order, the
  order of elements with different names and the notation of numbers do
  not count.
- Tests write every fixture again and compare it with the original, and
  compare the writer with IO-Tool's Java EFDI to ISOXML output on a new
  synthetic fixture, `synthetic-efdi-to-isoxml`, made by the harness in
  `testdata/golden/isoxml-writer/`.
- **efdi:** Conversion between ISOXML and EFDI, matching IO-Tool's Java
  conversion. `FromTaskDataSet` converts the time logs and device
  descriptions of an ISOXML transfer set to a `TimeLogSet` (a
  `DeviceDescription.bin` and one `TimeLog` per time log), with an explicit
  time zone for the record times. `TimeLogSet.Export` applies IO-Tool's EFDI
  download parameters (`ExportOptions`: time log selection, skip and time
  replacement). `TimeLogSet.WriteISOXML` and `WriteISOXMLZip` write a
  TASKDATA set with the root module's `SetWriter`. `ReadTimeLogSetZip`
  (with `WithMaxBytes` for untrusted uploads) and `TimeLogSet.WriteZip`
  read and write EFDI zips. `ErrInvalidReference`, `ErrInvalidTimeLog`,
  `ErrInvalidDeviceDescription`, `ErrNoDeviceDescription`, `ErrNoTimeLog`,
  `ErrTimeLogNotFound`, `ErrDuplicateTimeLog` and `ErrSetTooLarge` report
  failures. The doc comments list where the output reproduces Java's
  oddities, where it differs (fixed position values in a time log header,
  the device order of a single time log), and where it fails because Java
  writes a broken set. Golden tests compare every case of
  `efdi/testdata/convert/cases.json` with the output of IO-Tool's Java code.
- **efdi:** The module now requires the root module,
  `github.com/DKE-Data/isoxml-go`, at a pseudo-version of `main`; the
  first `efdi/` release should require the root release that contains the
  writer.

### Changed

- **Breaking** (against earlier `main` pseudo-versions; the decoder has not
  been released): `TimeLogDecoder` reads every record of a binary time log by
  the layout of its header, in file order, whatever its time. It no longer
  resynchronises like IO-Tool's Java decoder, which took a record more than
  three days after the previous one, or more than an hour earlier on the
  same day, for damage and skipped bytes until a later record fitted; a
  task paused over a weekend or a clock set back lost or garbled records.
  A record that cannot be read whole is now an error, not a record with an
  issue:
  - `Next` returns a `*TimeLogRecordError` (record number, byte offset and
    `TimeLogIssueTruncated` or `TimeLogIssueValueIndex`), which wraps
    `ErrInvalidTimeLogRecord`. `Next` may be called again after it: it goes
    on after a record with a value index the header lacks, reading it to
    the end its value count gives, and returns `io.EOF` after a truncated
    record. `Records` stops at the first error, as before.
  - `isoxml.Relaxed(&warnings)`, passed to `OpenTimeLog` or
    `NewTimeLogDecoder` (both now take `...ReadOption`), skips such records
    instead and adds a `WarningSkippedRecord` warning (with the new
    `Warning.Record`) for each, capped like the other warnings. A set read
    with `Relaxed` does not relax its time logs.
  - `TimeLogRecord.Issue`, `TimeLogRecord.SkippedBytes`,
    `TimeLogIssueSkippedBytes`, `TimeLogIssueSameTime` and
    `TimeLogIssueEarlierTime` are removed; repeated and earlier times are
    ordinary records. `HasTime` is true on every decoded record.

  Migration: drop checks of `rec.Issue`. Code that kept going past damaged
  records, such as a count of complete records, either handles the
  `*TimeLogRecordError` (`errors.As`) and calls `Next` again, or opens the
  time log with `OpenTimeLog(ref, isoxml.Relaxed(&warnings))`. Code that
  returns the error of `Records` now rejects damaged files that used to
  decode. To report a repeated or earlier time, as IO-Tool's validator
  does, compare each record's `Time` with the previous record's. A damaged
  file whose stray bytes Java skipped now gives an error at those bytes,
  usually `TimeLogIssueValueIndex`; stray bytes misalign every later
  record, and a value count that runs past the end of the file ends the
  decoding, so the rest of the file is lost.
- **efdi:** reads binary time logs with the root `isoxml.TimeLogDecoder`,
  which now decodes by layout, instead of its own layout decoder, and
  requires the root module at that change. The output, errors and warnings
  are unchanged.
- **efdi:** **Breaking:** the conversions between ISOXML and EFDI no longer
  reproduce the bugs of IO-Tool's Java converter; they follow ISO 11783-10
  and the EFDI model, so their output changes and broken input that Java
  cut short or wrote broken is now an error. No exported name or signature
  changed, except that the internal Java helpers are gone. In detail:
  - `FromTaskDataSet` carries the device process data property (DPD C)
    and the time log type (TLG C), keeps the sign of negative ISOXML IDs in
    UID numbers (`DVC-1` is -1), reads the position status and number of
    satellites as unsigned bytes, and converts an empty binary file to a
    `TimeLog` without records. It reads the records of a binary time log by
    their layout: a record more than three days after the previous one, or
    earlier than it, is converted, where IO-Tool's Java decoder's
    resynchronisation took it for damage and skipped it.
  - `FromTaskDataSet` fails, naming the time log and the record or DLV,
    where Java ended the time log early, left it out or read 0: on a
    truncated record or a value index the header lacks, a parameter group
    DLV without its PGN, start bit or stop bit, a TLG C that is not a
    number (`ErrInvalidTimeLog`), a DLV that refers to a missing device
    element, whatever the number of time logs (`ErrInvalidReference`), a
    time log whose header or binary file is missing
    (`isoxml.ErrMissingFile`), and a device attribute that does not parse
    or a property value or offset beyond 32 bits
    (`ErrInvalidDeviceDescription`).
  - `WriteISOXML` tells value columns apart by device element and DDI
    (Java merged columns whose device element number XOR DDI was equal and
    wrote values into the wrong column), lets a device element refer to
    each process data and property DDI once (Java de-duplicated by a hash
    that ignored the DDI), writes the position status as recorded (fixed
    when it does not vary, logged otherwise; Java fixed the last valid one),
    the altitude in millimetres (Java multiplied it by 1000), coordinates
    rounded rather than truncated to 10⁻⁷ degrees, and `TLG B` as the
    length of the binary file (Java counted values a record logs twice).
  - `WriteISOXML` fails where Java wrote a wrapped or partial result: on a
    value, offset, property value or altitude beyond 32 bits, a position
    status beyond a byte or a record time outside the days a binary file
    counts (`ErrInvalidTimeLog` or `ErrInvalidDeviceDescription`), a record
    value that refers to a missing device element (`ErrInvalidReference`;
    Java kept the task without files), and a reference to a missing device
    object or one of the wrong kind, a missing parent, duplicate object IDs
    or device element UIDs (`ErrInvalidDeviceDescription`). A value
    presentation reference of 65535, ISO 11783-10's null object ID, means
    none, as 0 does. A parent may now follow its child. Of two process data
    of one device element with the same DDI, the first is referred to. Time
    logs without records are still left out, as an ISOXML task needs the
    day of a first record.
  - `Export` applies `Skip` on its own, and to each exported time log: it
    leaves out the first `Skip` records of every time log, with or without
    `ReplaceTime`; Java applied it only with `ReplaceTime` and carried it
    over into the next time log. A time log that `Skip` empties is exported
    without records, and moving records keeps the other fields of the time
    log. A record without a start fails with `ErrInvalidTimeLog` when the
    records are moved; Java moved it as if it started in 1970.

  Migration: callers that relied on Java's output must accept the corrected
  one; input that now fails needs fixing at its source, or the relaxed mode
  that a later release adds. The conversion goldens are now the reviewed Go
  output; `-update-goldens` rewrites them, and `generate.sh` writes Java's
  output to a separate directory for comparison.

- **Breaking:** every element type of the model now has `UnmarshalXML` and
  `MarshalXML` methods and an unexported field, so that reading and writing
  a file keeps what the struct fields cannot hold. Attributes and child
  elements the model does not know (such as a manufacturer's `P094_` or
  `P231_` ones) and namespace declarations are written back, and an
  attribute is written exactly when the file had it: an optional attribute
  with the value 0 (`TSK H="0"`) is no longer dropped, one present but empty
  (`TSK H=""`) is written empty, and an absent one (`PGP C`) is no longer
  written empty. Elements built in code are written by their struct tags,
  as before; a parsed element writes a value set in code, but an explicit
  zero that is set back to zero stays. No exported name or signature
  changed. Migration:
  - `MarshalTaskData` output for a parsed file now carries this content;
    filter unknown content yourself if you relied on it being dropped.
  - A parsed element with such content is no longer `==` or
    `reflect.DeepEqual` to the same element built in code. Compare the
    exported fields, or compare `CanonicalXML` output; `go-cmp` needs
    `cmpopts.IgnoreUnexported` for the model's types.
  - A type of yours that embeds a model type promotes its `MarshalXML` and
    `UnmarshalXML`; give your type its own methods or stop embedding.
  - Struct literals without field names do not compile any more; name the
    fields.

### Fixed

- Marshalling a binary point writes the attributes its file holds with an
  empty value, as read, instead of `C="0" D="0"`.

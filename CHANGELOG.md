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
  through `Next` or the `Records` iterator, with bounded memory. Like
  IO-Tool's decoder, it resynchronises after damaged bytes and reports
  damaged records with a `TimeLogIssue` instead of failing.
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

### Fixed

- Marshalling a binary point writes the attributes its file holds with an
  empty value, as read, instead of `C="0" D="0"`.

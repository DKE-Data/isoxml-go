# isoxml-go

This is an internal agrirouter library for working with ISOXML taskdata format (ISO 11783-10).

It is not intended for use outside of agrirouter, and no support is guaranteed due to the limited intended scope of this lib.

## Versioning

Releases follow semantic versioning with one rule while the library is below 1.0:
breaking changes ship only in minor bumps (`v0.1.x` → `v0.2.0`), and patch bumps
(`v0.2.0` → `v0.2.1`) contain only backward-compatible additions and fixes.
Pin an exact version and read [CHANGELOG.md](CHANGELOG.md) before upgrading.
Releases up to `v0.0.6` predate this rule.

## Development

`make` runs `go mod tidy`, `go vet`, `golangci-lint` and the race-enabled tests
in both modules: the root module and the [`efdi`](efdi/README.md) sub-module with
the generated EFDI protobuf code. `make generate` regenerates that code.
CI runs the same checks on every pull request and on `main`, fails when a `go.mod`
is not tidy or the generated EFDI code is stale, and verifies the fixture checksums.
Real-world test fixtures live in [`testdata/`](testdata/README.md); read its rules
before adding one, because this repository is public.

## Reading a transfer set

`ReadTaskDataSetZip`, `ReadTaskDataSetDir` and `ReadTaskDataSet` (for any `fs.FS`)
read a whole transfer set: they find `TASKDATA.XML` ignoring case at any depth,
merge the external files that `XFR` elements refer to, read `LINKLIST.XML`, and
accept files in ISO-8859-1, ISO-8859-15, windows-1252, US-ASCII and UTF-16 as well
as UTF-8. Pass `WithMaxXMLBytes` for untrusted uploads.

```go
set, err := isoxml.ReadTaskDataSetZip(file, size, isoxml.WithMaxXMLBytes(256<<20))
if err != nil {
	return err
}
for _, ref := range set.BinaryFiles() { // TLG and grid files, not decoded
	fmt.Println(ref.Kind, ref.Name, ref.BinaryPath)
}
```

`Relaxed(&warnings)` reads a set whose XML has attribute values that do not
parse (`xs:decimal "abc"`, a byte of 300): such a value is dropped, as if the
attribute were absent, and a `Warning` names the file, line, element and
attribute. XML that is not well-formed and missing files still fail. A
`Warnings` keeps the first `Max` warnings (default `DefaultMaxWarnings`, 100)
and counts the rest. Without `Relaxed`, an attribute that does not parse fails
the read.

```go
var warnings isoxml.Warnings
set, err := isoxml.ReadTaskDataSetZip(file, size, isoxml.Relaxed(&warnings))
// warnings.List(), warnings.Dropped()
```

## Grids and geometry

`TaskDataSet.ReadGrid` decodes a grid file of type 1 or 2, and the `Geometry`
methods of `Polygon`, `LineString` and `Point` return coordinates with their
attributes. Polygon rings come closed, exterior rings counter-clockwise and holes
clockwise; `Ring.Clockwise` gives the shapefile orientation. Pass the set as the
`BinaryPointReader` so that binary point files (`PNT*.BIN`) are read, and set
`WithMaxBinaryBytes` for untrusted uploads: `WithMaxXMLBytes` does not count
binary files.

```go
task := set.TaskData.Task[0]
cells, err := set.ReadGrid(task, task.Grid[0])
if err != nil {
	return err
}
for _, v := range cells.Cell(0, 0).Values { // row 0 is the southernmost
	fmt.Println(v.ProcessDataVariable.ProcessDataDDI, v.Value)
}
boundary, err := set.TaskData.Partfield[0].Polygon[0].Geometry(set)
```

The library does not write GIS formats such as shapefiles or GeoPackage.

## Validating a transfer set

`DefaultRuleSet` holds IO-Tool's `isoxml.json` rules, and `LoadRuleSet` reads
another rule file in the same format. The rule file is embedded in binaries
that use this package and is MIT-licensed; distribute its notice from
[isoxml/rules/LICENSE](isoxml/rules/LICENSE) with them.
`ValidateTaskDataSet`, `ValidateTaskDataSetDir` and `ValidateTaskDataSetZip`
check a whole transfer set. They return findings as
data: a `Rule` identifier, a `Severity` and a `Location` (file, line and
element path). The order is stable: file by file, then in document order.

```go
findings, err := isoxml.DefaultRuleSet().ValidateTaskDataSetZip(file, size,
	isoxml.WithValidationMaxXMLBytes(256<<20))
if err != nil {
	return err
}
for _, f := range findings {
	fmt.Println(f.Severity, f.Rule, f.Location.File, f.Location.Line, f)
}
```

By default every element of TASKDATA.XML, its external files, LINKLIST.XML and
the TLG headers is checked. `WithIOToolScope` reports only what IO-Tool's Java
validator reported: the root of TASKDATA.XML and its direct children. The
tests compare both modes with the Java output on every fixture.

## Decoding time logs

`TaskDataSet.OpenTimeLog` reads a TLG header and streams the records of its
binary file, one at a time, so memory use does not grow with the file. Each
record has its time, its position and the raw value of each logged DDI.
`DescribeDataLogValue` resolves a value column to its device element, device
process data and value presentation, and `Scaling.Apply` turns a raw value
into a display value. The decoder reads every record by the layout of the
header, whatever its time: unlike IO-Tool's Java decoder, it does not take a
gap of days or a clock set back for damage. A record that cannot be read
whole, cut off or with a value index the header lacks, is a
`*TimeLogRecordError`; pass `isoxml.Relaxed(&warnings)` to `OpenTimeLog` to
skip such records with a warning instead. The scaling matches IO-Tool's Java
implementation; the doc comment of `ScalingOf` lists the few deliberate
differences.

```go
func printTimeLog(set *isoxml.TaskDataSet, ref *isoxml.BinaryFileReference, loc *time.Location, dictionary isoxml.DDILookup) error {
	dec, err := set.OpenTimeLog(ref)
	if err != nil {
		return err
	}
	defer dec.Close()
	// Resolve each value column once, not per record.
	header := dec.Header()
	sources := make([]*isoxml.DataLogValueSource, len(header.DataLogValues))
	for i, dlv := range header.DataLogValues {
		if sources[i], err = set.TaskData.DescribeDataLogValue(dlv, dictionary); err != nil {
			return err
		}
	}
	for rec, err := range dec.Records() {
		if err != nil {
			return err
		}
		// The binary file stores local time without a zone; loc supplies it.
		at, err := rec.Time.Time(loc)
		if err != nil {
			return err
		}
		for _, v := range rec.Values {
			src := sources[v.Index]
			fmt.Println(at, rec.Position.North, rec.Position.East, src.Designator,
				src.Scaling.Apply(int64(v.Raw)), src.Scaling.Unit)
		}
	}
	return nil
}
```

The library contains no DDI data dictionary: the ISO 11783-11 dictionary is
licensed by ISO. Implement `DDILookup` over the copy you are licensed to use
and pass it to `DescribeDataLogValue` or `ResolveDDI`. The proprietary range
and the reserved DDI resolve without it.

## Writing a transfer set

To convert between ISOXML and EFDI, use the [`efdi`](efdi/README.md) module.

`TaskDataSet.WriteZip` and `WriteDir` write a set that was read:
TASKDATA.XML (with the external files merged in) and LINKLIST.XML from the
model, and the time log, grid, binary point and attached files copied
unchanged. Reading and writing keeps what the model does not know, such as
proprietary `P`-prefixed attributes and elements, and writes an attribute
exactly when the file had it, so the written XML has the same
`CanonicalXML` form as the file read. Coordinates with more than the nine
fraction digits ISO 11783-10 allows are rounded to nine.

To build a set, allocate object IDs and file names with an `IDAllocator`
and write the files with a `SetWriter`:

```go
ids := isoxml.NewIDAllocator(td.DataTransferOriginAttr) // negative IDs for a task controller's set
ids.ReserveAll(td)                                      // when td already holds elements
detID, err := ids.Next("DET")                           // "DET1", for elements other elements refer to
// ... build the model; then fill the remaining IDs and file names:
if err := ids.AssignIDs(td); err != nil {
	return err
}
w := isoxml.NewZipSetWriter(out)
enc, err := w.CreateTimeLog(tlg, header) // writes TLG00001.XML, records go to TLG00001.BIN
if err != nil {
	return err
}
for _, rec := range records {
	if err := enc.Encode(rec); err != nil {
		return err
	}
}
if err := enc.Close(); err != nil {
	return err
}
tlg.Filelength = uint64(enc.Written())
cells, err := grid.NewCells(task) // or the GridCells that ReadGrid returned
if err != nil {
	return err
}
if err := cells.SetValues(0, 0, 1500); err != nil { // a type 2 grid; SetTreatmentZone for type 1
	return err
}
if err := w.WriteGrid(cells); err != nil {
	return err
}
if err := w.WriteTaskData(td); err != nil {
	return err
}
return w.Close()
```

The encoder rounds coordinates to 10⁻⁷ degrees, so decoded records are
written back unchanged; pass coordinates through `TruncateTimeLogDegrees`
to store them as IO-Tool's Java writer does. The files go next to each other
at the root of the zip or directory, as IO-Tool's Java writer puts them. `AssignIDs` numbers a set built from
scratch as IO-Tool's Java writer does; the tests compare the writer with the
Java output.

## Library Design

The library provides a set of Go structs that mirror the structure of ISOXML taskdata files directly, with struct tags for XML marshaling/unmarshaling. 
Structures themselves represent taskdata format in its original form with any transformations to golang types being done via accessor methods.

For example this is allocation stamp structure:

```go
type AllocationStamp struct {
	Start    string    `xml:"A,attr"`
	Stop     string    `xml:"B,attr,omitempty"`
	Duration uint64    `xml:"C,attr,omitempty"`
	Type     string    `xml:"D,attr"`
	Position *Position `xml:"PTN,omitempty"`
}
```

The name of struct is `AllocationStamp` as is described in the standard, names of fields `Start`, `Stop`, etc are all also as described in the standard.
Using `Start` and `Stop` fields directly might not be possible for situations when client code needs to work with these values as timestamps, so a transformation to `time.Time` type is required.

Standard defines that `Start` and `Stop` are ISO8601 timestamps and this understanding is encoded in accessor methods:

```go
func (s *AllocationStamp) StartTime(loc *time.Location) (time.Time, error)
func (s *AllocationStamp) StopTime(loc *time.Location) (time.Time, error)
```

These methods would return native `time.Time` values for `Start` and `Stop` fields correspondingly.
An important note: these methods take optional `*time.Location` parameter, which allows to specify timezone for parsing timestamps.
This is because ISO8601 timestamps can be either timezone-aware (with `Z` suffix or timezone offset) or timezone-naive (without any timezone information). 
In the latter case, library will assume that timestamps are in the timezone specified by `loc` parameter, and if it is `nil` lirary would not make any assumptions in regards to timezone and would return an error to avoid hard-to-debug timestamp bugs.

This example demonstrates several important design choices of the library:
1. Structs mirror ISOXML structure directly, with no transformations to Go types at XML unmarshaling/marshaling stage.
2. Any transformations to Go types are done via accessor methods, which also encode any assumptions or special handling required by the standard (like timezone handling for timestamps).
3. Library follows specification as closely as possible and in case of any ambiguities or edge cases in the standard, library errs on the side of caution and might return an error instead of potentially incorrect data.


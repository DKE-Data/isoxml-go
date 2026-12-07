# Conversion goldens

`cases.json` lists conversions and, for each, the output IO-Tool's Java code
wrote. `TestConvert_Synthetic` in `convert_test.go` runs every case and
compares:

- `isoxml-to-efdi`: `FromTaskDataSet` against `MainIsoXmlParser.efdi`, each
  zip entry with `proto.Equal`. Java orders the devices of a set with one
  time log by a random key, so for those the devices are compared sorted.
- `efdi-to-isoxml`: `WriteISOXMLZip` against `MainEfdiParser.isoxml`, XML
  files by `isoxml.CanonicalXML`, binary files byte for byte.
- `export`: `TimeLogSet.Export` against IO-Tool's EFDI download,
  `FileService.getIsoXmlAsEfdi`, with its `timelog`, `skip` and
  `replaceTime` parameters, on a stored EFDI (`inputType` `efdi`) or ISOXML
  file.

A case can set `javaEndsEarly` to the time logs that Java ends before their
first record because its reader mistakes the type of a header value; Go
must convert more records, and Java's must be Go's first ones. A case with
`javaFails` checks that Go returns an error where Java writes no usable
output.

`outputs.sha256` freezes Go's own output of every case byte for byte: the
SHA-256 of each EFDI zip, of each file of each ISOXML set and of each error
message, as `shasum -a 256` prints them. The in-memory conversions wrote
them before the conversions streamed (commit `754e8fe`), and
`TestConvert_OutputsUnchanged` checks the streaming conversions against
them. A change that means to change an output rewrites the file with
`go test -run TestConvert_OutputsUnchanged -update-outputs` and explains
the difference.

## Inputs

All inputs are invented or already published in this repository:

- `synthetic-isoxml/` is built from `syntheticISOXMLFiles` in
  `convert_fixture_test.go`: negative IDs, a parameter group value (DDI
  DFFE), a device that no value refers to, every position value but the GPS
  UTC ones, and a time that occurs twice in Europe/Berlin.
- `synthetic-edge.efdi.zip` is built from `syntheticEdgeSet` in
  `convert_edge_test.go`, with the cases where Java's EFDI to ISOXML
  conversion does something particular; its doc comment lists them.
- The other inputs are fixtures of `../../../testdata/`.

After changing the Go source of the synthetic inputs, run
`go test -run 'TestSyntheticISOXML|TestSyntheticEdge' -update-convert-fixture`
and regenerate the goldens.

## Regenerating the goldens

`ConvertGolden.java` calls IO-Tool's Java code, and `generate.sh` runs it
for every case of a `cases.json`. Both are this repository's code; the Java
code they call lives in DKE's IO-Tool repository, which is not public.
Export its `backend/` with `git archive` (the goldens were made at
`ed13afa1`), then build it with Java 17, Maven 3.8.5 and protoc 3.16.1:

```sh
mvn -o -q -DskipTests -Dmaven.test.skip=true install dependency:copy-dependencies
CP="$PWD/backend/target/classes:$PWD/backend/target/dependency/*"
```

From `efdi/`, run

```sh
testdata/convert/generate.sh testdata/convert "$CP"
```

It zips directory inputs, runs each conversion with `-Duser.timezone` set
to the case's `timeZone` (Java reads time log times in the JVM's default
zone), and fails when Java fails unexpectedly. A golden that is a directory
is left alone: `../../../testdata/taskdata/synthetic-efdi-to-isoxml` was
made by `../../../testdata/golden/isoxml-writer/`.

Java's zips are not byte-stable (entry times, and the random device order
above), so regenerating changes them even when their content is the same.

## Fixtures that cannot be published

IO-Tool's own fixtures and demo data may not be published here. Put them,
a `cases.json` in the format above and the goldens `generate.sh` writes for
it into one directory, and run

```sh
EFDI_CONVERT_GOLDEN_DIR=/path/to/dir go test -race -run TestConvert_Golden ./...
```

`TestConvert_Golden` skips when `EFDI_CONVERT_GOLDEN_DIR` is unset.

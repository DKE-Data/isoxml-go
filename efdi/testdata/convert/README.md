# Conversion goldens

`cases.json` lists conversions and, for each, its expected output, the
golden. `TestConvert_Synthetic` in `convert_test.go` runs every case and
compares:

- `isoxml-to-efdi`: `FromTaskDataSet`, each zip entry with `proto.Equal`.
- `efdi-to-isoxml`: `WriteISOXMLZip`, XML files by `isoxml.CanonicalXML`,
  binary files byte for byte.
- `export`: `TimeLogSet.Export`, IO-Tool's EFDI download, with its
  `timelog`, `skip` and `replaceTime` parameters, on a stored EFDI
  (`inputType` `efdi`) or ISOXML file, each zip entry with `proto.Equal`.

A case with `error` has no golden: the conversion must fail with an error
whose message contains it.

The goldens are the conversions' own output, reviewed. They began as the
output of IO-Tool's Java code (`ConvertGolden.java`, below), which the
conversions reproduced until they dropped Java's bugs; the 041 change of
the CHANGELOG lists how they differ. After a change that means to change
an output, rewrite them with

```sh
go test -run 'TestConvert_Synthetic' -update-goldens
```

and review the difference before committing it. The cases run in order,
so a golden that is the input of a later case (the `.efdi.zip` of an
`isoxml-to-efdi` case) is rewritten first.

`outputs.sha256` freezes the streaming output of every case byte for byte:
the SHA-256 of each entry of each EFDI zip and of a manifest of its
entries, of each file of each ISOXML set and of each error message, as
`shasum -a 256` prints them. `TestConvert_OutputsUnchanged` checks the
streaming conversions against them; rewrite them with
`go test -run TestConvert_OutputsUnchanged -update-outputs` and explain the
difference.

## Inputs

All inputs are invented or already published in this repository:

- `synthetic-isoxml/` is built from `syntheticISOXMLFiles` in
  `convert_fixture_test.go`: negative IDs, a parameter group value (DDI
  DFFE), a device that no value refers to, every position value but the GPS
  UTC ones, and a time that occurs twice in Europe/Berlin.
- `synthetic-edge.efdi.zip` is built from `syntheticEdgeSet` in
  `convert_edge_test.go`, with the cases where Java's EFDI to ISOXML
  conversion did something particular; its doc comment lists them. Part of
  it cannot be written as ISOXML, so its `efdi-to-isoxml` case fails.
  `synthetic-edge-valid.efdi.zip`, from `syntheticEdgeValidSet`, leaves
  that part out and converts.
- The other inputs are fixtures of `../../../testdata/`.

After changing the Go source of the synthetic inputs, run
`go test -run 'TestSyntheticISOXML|TestSyntheticEdge' -update-convert-fixture`
and rewrite the goldens.

## Java's output

`ConvertGolden.java` calls IO-Tool's Java code, and `generate.sh` runs it
for every case of a `cases.json` that expects no error, to compare the
conversions with Java. Both are this repository's code; the Java code they
call lives in DKE's IO-Tool repository, which is not public. Export its
`backend/` with `git archive` (the first goldens were made at `ed13afa1`),
then build it with Java 17, Maven 3.8.5 and protoc 3.16.1:

```sh
mvn -o -q -DskipTests -Dmaven.test.skip=true install dependency:copy-dependencies
CP="$PWD/backend/target/classes:$PWD/backend/target/dependency/*"
```

From `efdi/`, run

```sh
testdata/convert/generate.sh testdata/convert "$CP" /tmp/java-output
```

It zips directory inputs, runs each conversion with `-Duser.timezone` set
to the case's `timeZone` (Java reads time log times in the JVM's default
zone), and writes Java's output under the output directory at the golden's
path. Java's zips are not byte-stable (entry times, and a random device
order for a set with one time log), so compare their content.

## Fixtures that cannot be published

IO-Tool's own fixtures and demo data may not be published here. Put them,
a `cases.json` in the format above and their goldens into one directory
(`-update-goldens` with `TestConvert_Golden` writes them), and run

```sh
EFDI_CONVERT_GOLDEN_DIR=/path/to/dir go test -race -run TestConvert_Golden ./...
```

`TestConvert_Golden` skips when `EFDI_CONVERT_GOLDEN_DIR` is unset.

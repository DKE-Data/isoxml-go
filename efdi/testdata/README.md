# Test data

`payloads/` holds EFDI Timelog zips, each with a `DeviceDescription.bin`
(`ISO11783_TaskData`) and one `TimeLog` per other entry, the layout agrirouter
and IO-Tool use. Next to each zip, a directory of the same name holds the JSON
that protobuf-java-util 3.16.1 prints for each entry with
`JsonFormat.printer().includingDefaultValueFields()`, as IO-Tool's Java
backend does. `payload_test.go` checks that every entry decodes into known
fields only, re-encodes `proto.Equal`, and that `MarshalJSON` and
`UnmarshalJSON` agree with the Java JSON.

## Synthetic payloads

`payloads/synthetic-timelog.zip` contains invented data only. It is built
from `syntheticEntries` in `synthetic_test.go`, which `TestSyntheticZip`
keeps in step with the zip. After changing that source:

1. Run `go test -run TestSyntheticZip -update` to rewrite the zip.
2. Regenerate the Java JSON as described below.

This repository is public. Do not add payloads that you did not create, unless
their source publishes them under a licence compatible with Apache-2.0 and
they contain no personal data.

## Fuzz corpus

`fuzz/FuzzTimeLogWireReader/` holds inputs that `go test -fuzz` found, which
`FuzzTimeLogWireReader` replays on every run. They are invented bytes.

## Regenerating the Java JSON

`java/DumpJson.java` prints one zip entry with the IO-Tool printer. With
protoc 3.16.1, Java 17 and the protobuf-java 3.16.1, protobuf-java-util
3.16.1, gson, guava and failureaccess jars on `CP`, run from `efdi/`:

```sh
out=$(mktemp -d)
protoc -Iproto --java_out="$out" proto/agrirouter/technicalmessagetype/efdi.proto
javac -d "$out" -cp "$CP" $(find "$out" -name '*.java') testdata/java/DumpJson.java
unzip -o -d "$out/zip" testdata/payloads/synthetic-timelog.zip
for e in DeviceDescription.bin TLG00001.bin; do
  java -cp "$CP:$out" DumpJson "$out/zip/$e" "testdata/payloads/synthetic-timelog/$e.json"
done
```

This prints the same JSON, byte for byte, as IO-Tool's own generated
`GrpcEfdi` classes.

## Payloads that cannot be published

IO-Tool's golden EFDI payloads may not be published in this repository. To
check them, put the zips in a directory, add the Java JSON for each entry in
the layout above (`<zip name without .zip>/<entry>.json`), and run:

```sh
EFDI_GOLDEN_DIR=/path/to/dir go test -race -run TestPayloads_Golden -v ./...
```

`TestPayloads_Golden` skips when `EFDI_GOLDEN_DIR` is unset. It skips the
JSON comparison for an entry without a JSON file, but fails when no entry has
one.

# Writer goldens

`EfdiToIsoxmlGolden.java` runs IO-Tool's Java EFDI to ISOXML conversion
(`MainEfdiParser.isoxml`, which writes with `IsoxmlCreator` and `TimeLog`)
and saves the ISOXML zip it writes.

- `synthetic-efdi-to-isoxml.efdi.zip` is the EFDI input that its
  `synthetic` mode builds: an invented sprayer and tractor, with invented
  names, NAMEs and labels, and two time logs. One logs no altitude and has
  repeated values; the other logs the altitude in the southern hemisphere.
- `../../taskdata/synthetic-efdi-to-isoxml/` holds the Java output for it,
  unchanged.

`TestWriter_MatchesJavaWriter` in `isoxml/writer_golden_test.go` removes the
object IDs and time log file names from the Java output, allocates them
again with `IDAllocator.AssignIDs`, writes the time log headers and records
with `MarshalTimeLogHeader` and `TimeLogEncoder`, and checks that every XML
file has the canonical form of Java's and every binary file the same bytes.

## How the files were made

The Java code lives in DKE's IO-Tool repository (not public), in
`backend/efdi-parser`, `backend/isoxml-parser` and `backend/common-parser`,
at commit `3521438e`. Export `backend/` with `git archive`, then build and
run:

```sh
mvn -o -q -DskipTests -pl efdi-parser,isoxml-parser -am package dependency:copy-dependencies
CP="efdi-parser/target/efdi-parser-1.0.0.jar:isoxml-parser/target/isoxml-parser-1.0.0.jar:efdi-parser/target/dependency/*:isoxml-parser/target/dependency/*"
javac -d out -cp "$CP" EfdiToIsoxmlGolden.java
java -cp "out:$CP" EfdiToIsoxmlGolden synthetic synthetic-efdi-to-isoxml.efdi.zip synthetic.zip
```

and unzip `synthetic.zip` into `testdata/taskdata/synthetic-efdi-to-isoxml/`.

## IO-Tool's own fixtures

IO-Tool's EFDI fixtures and demo data are not published. To compare the
writer with Java on them, convert each with `EfdiToIsoxmlGolden efdi
<efdi.zip> <name>.zip`, or `EfdiToIsoxmlGolden isoxml <isoxml.zip>
<name>.zip` for an ISOXML set (Java converts it to EFDI first), put the
outputs in one directory and run

```sh
ISOXML_WRITER_GOLDEN_DIR=<directory> go test ./isoxml -run TestWriter_MatchesJavaWriter
```

Java's file length (TLG `B`) counts every value an EFDI record logs, also
when a record logs the same value twice and the binary file holds it once,
so it can be larger than the file. The test keeps Java's value: computing
it is the converter's job.

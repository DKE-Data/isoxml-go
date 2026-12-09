# Golden time log records

Each `<fixture>.json` lists, for every TLG of `../../taskdata/<fixture>/`,
what IO-Tool's Java implementation reads from it:

- `columns`: per logged DLV, the DDI, the designator, and the unit, scale,
  offset and number of decimals of its value presentation, from
  `IsoXmlTimelogReader`.
- `records`: per record, from `TimeLog`/`TimeLogEntry`, the time as days
  and milliseconds, the record error, every position value, and each
  logged value as `[DLV index, raw value, scaled value]`. `utc` is the time
  read as UTC; `local` is the time `IsoXmlTimelogReader` returns for the
  zone named in `zone`, with its scaled values.

Java reads the position status, the number of satellites and the GPS UTC
time as signed `byte` and `int`; `GoldenDump` prints them unsigned, as the
Go decoder types them. The bits are the same.

`TestTimeLog_MatchesJavaDecoder` in `isoxml/time_log_golden_test.go`
compares the Go decoder and scaling with these files, up to the first
record Java found damaged (stray bytes, an undeclared value index or a
cut-off record). The Go decoder reads records by their layout and does not
resynchronise like Java, so it fails on that record instead.

## How the files were made

The Java implementation lives in DKE's IO-Tool repository (not public), in
`backend/isoxml-parser` and `backend/common-parser`, at commit `3daed23e`.
`GoldenDump.java` in this directory was compiled against those two modules
(Java 17, `mvn install` of both modules) and run once per fixture:

```sh
java -cp "out:isoxml-parser.jar:common-parser.jar:<their dependencies>" \
  GoldenDump testdata/taskdata/<fixture> <fixture> > testdata/golden/timelog/<fixture>.json
```

Only the output is used by the tests. Regenerate it the same way when a
fixture with a binary time log is added.

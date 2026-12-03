# Test data

`taskdata/` holds ISO 11783-10 TASKDATA sets that the tests in `isoxml/`
parse and round-trip. Each directory is one transfer set. Most are real
sets, copied byte for byte from a public repository published under the
Apache License 2.0, the same licence as this repository. The directories
named `synthetic-*` were written by hand for this repository. Their names
and places are invented; the device NAMEs and structure labels in
`synthetic-version4-elements` are taken from the Apache-2.0 fixtures
`deutz-fahr-external-files` and `kverneland-imt-timelog`. Datasets from
DKE's own tools were not used: they are released for internal use only, or
contain names of real people. `SHA256SUMS`
lists the checksum of every file; run `shasum -a 256 -c ../SHA256SUMS` from
`taskdata/` to verify them.

## Rules for adding a fixture

This repository is public. Add a file only when its source already
publishes it under a licence compatible with Apache-2.0, or when you
generated it yourself. Before committing:

- Check every designator and contact attribute (`CTR`, `FRM`, `WKR`, `PFD`,
  `TSK`) for names, addresses, e-mail addresses or phone numbers of real
  people. Skip the file, or pick another one, when it contains any.
- Never commit data that a customer or partner released only for internal
  use, even when it is stored in another DKE repository.
- Never commit the ISOBUS data dictionary (`isobus_ddentity.csv` or exports
  of it). It is licensed from ISO and may not be redistributed.
- Record the source below and add the file to `SHA256SUMS`.

## Sources

| Directory | Origin | With TLG | Source |
| --- | --- | --- | --- |
| `agco-field-logistics-guidance` | Guidance export from AGCO Field Logistics (geo-bird), version 4 | no | [Josephinum-Research/isoxml-py] `test/resources/isoxml/v4/geobird/guidance_v4-4/` |
| `cci-timelog-headers` | CCI task controller 3.0 recording, anonymised by the publisher, 21 timelogs | yes, headers only | [dev4Agriculture/isoxml-dotnet] `Dev4Agriculture.ISO11783.ISOXML.Test/testdata/TimeLogs/BrokenTimeLogs/` |
| `cnh-intelliview-guidance` | New Holland T7 with an IntelliView 12 terminal (CNH Industrial), guidance patterns and link list | no | [Josephinum-Research/isoxml-py] `test/resources/isoxml/v4/cnh_export/` |
| `deutz-fahr-external-files` | Deutz-Fahr 6140 (SDF Guidance task controller) with Farmdok, external files (XFR) and link list | no | [Josephinum-Research/isoxml-py] `test/resources/isoxml/v4/deutz_export/` |
| `farmdok-seeding-prescription` | Farmdok seeding prescription map, version 4.3 | no | [Josephinum-Research/isoxml-py] `test/resources/isoxml/v4/farmdoc/seeding/` |
| `kverneland-imt-timelog` | Kverneland Group IMT task controller, plugfest devices, timelog and two type 2 grids | yes | [dev4Agriculture/isoxml-dotnet] `Dev4Agriculture.ISO11783.ISOXML.Test/testdata/LoadFromStream/SingleDPD.zip`, extracted |
| `onesoil-grid-type2` | OneSoil variable-rate map, version 3, three type 2 grids | no | [Josephinum-Research/isoxml-py] `test/resources/isoxml/v3/onesoil_demo/` |
| `synthetic-geometry` | Invented set with a type 1 grid, a partfield boundary whose exterior ring is clockwise, unclosed and repeats a point, a hole and an unusable hole, a polygon whose ring is a binary point file (`PNT00001.BIN`), a fence line string and a point | no | Written for this repository |
| `synthetic-latin1` | Invented set with German names: `TASKDATA.XML` in ISO-8859-1, an external file in windows-1252 and a `LINKLIST.XML` in UTF-8 with a byte-order mark | no | Written for this repository |
| `synthetic-version4-elements` | Invented set with the version 4 elements BSN, CAT, GAN, GST and TCC, the root `lang` attribute, and the ID attributes of PNT, PLN and LSG | no | Written for this repository |

Source commits:

- [Josephinum-Research/isoxml-py] at `8ae036d71c88b327a9139d0e73602e84d961fe8c`
- [dev4Agriculture/isoxml-dotnet] at `4ce66504fd82acf2655d7e98cd998719bd78b830`

Expected grid values and polygon rings in the tests come from IO-Tool's Java
implementation, run on these public fixtures only: its `Grid`/`GridEntry`
classes for the cells, `IsoXmlPolygonReader` with `ShpWriter.ring` for the
rings, and `Geo.readBinaryPoints` for `PNT00001.BIN`. The grid tests compare a
SHA-256 sum of the Java output for every cell. The Java code reads `PointUp`
as a decimal although it is an integer, so it ignores that attribute; the
binary point file therefore leaves it out, and a unit test covers it instead.
Two differences from the Java code are deliberate and covered by unit tests:
a type 2 grid cell holds a value for every process data variable of its
template zone (Java counted only those with a value of 0), and a grid or
point file with missing or extra bytes is an error.

Known defects kept on purpose, because they are part of the real files:

- `cci-timelog-headers`: the binary timelog files are not included (the
  source publishes them deliberately corrupted, and they total about 4 MB).
  `TLG00003.xml` is truncated in the source; the tests expect it to fail.
- `onesoil-grid-type2` declares version 3 but uses point type 10, which
  version 4 introduced.

[Josephinum-Research/isoxml-py]: https://github.com/Josephinum-Research/isoxml-py
[dev4Agriculture/isoxml-dotnet]: https://github.com/dev4Agriculture/isoxml-dotnet

## Validation goldens

`validation/` holds what the rule validation tests compare against:

- `validation/synthetic-rule-violations/` is a transfer set written by hand
  for this repository. It breaks every rule of IO-Tool's Java validator at
  least once, at the depth IO-Tool's validator checks and deeper, and refers to a
  missing external file. Its names are invented. It is checked by the golden
  tests, not listed in `SHA256SUMS`, which covers the copies under
  `taskdata/`.
- `validation/java/<set>.validate.txt` is the output of IO-Tool's Java
  validator (`MainIsoXmlParser.validate`) for each set under `taskdata/`
  and `validation/`. `<set>.deep.txt` is the output of the same Java rule
  engine applied to every element of TASKDATA.XML and LINKLIST.XML. The
  outputs come from the harness in `validation/java-harness/`, run against
  IO-Tool's `isoxml-parser` module, with each set zipped as it is. The Java
  validator reads every file as UTF-8, so the outputs for
  `synthetic-latin1` come from a copy transcoded to UTF-8 with its XML
  declarations changed to match.

To regenerate them, build `backend/isoxml-parser` of IO-Tool with
`mvn -pl isoxml-parser -am package dependency:copy-dependencies`, compile the
harness against `target/isoxml-parser-1.0.0.jar` and `target/dependency/*`,
and run `java RunValidate <set>.zip` and `java RunValidateDeep <set>.zip`.

IO-Tool's own fixtures are not published. To compare against them, put each
as `<name>.zip` with its harness outputs `<name>.validate.txt` and
`<name>.deep.txt` in a directory and run the tests with
`ISOXML_VALIDATION_GOLDEN_DIR` set to it; `ISOXML_VALIDATION_RULES` may name
IO-Tool's copy of the rule file.

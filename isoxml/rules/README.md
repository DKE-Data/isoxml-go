# Validation rules

`isoxml.json` is the rule set that `DefaultRuleSet` embeds. It describes the
elements, attributes and allowed children of ISO 11783-10 TASKDATA, TLG header
and LINKLIST files: attribute types, required flags, ranges, lengths, enum
tables, reference targets and child-element cardinalities.

## Source and licence

The file is a byte-for-byte copy of
`parser/IsoxmlParser/src/main/resources/isoxml.json` in
[julianklose/sdsd](https://github.com/julianklose/sdsd) at commit
`0faf14c2d116981d8573b265e6199bbab9870c3a` (added there in `79db187258`,
2020-09-28). That repository is published under the MIT licence by
Hochschule Osnabrück and DFKI GmbH; the licence text is in [LICENSE](LICENSE)
and must stay next to the file.

SHA-256: `61abe85131b302839713b6e45ad060a5bb060b9b3ca2df175e81de27f1155599`.

IO-Tool's Java validator loads the same rules: its copy differs only in
whitespace, and both parse to the same JSON value.

The file states facts about the ISO 11783-10 data format (element and
attribute codes, value types and ranges, enumeration names) that ISO also
publishes as the freely downloadable ISO 11783-10 XML schema. It contains no
text of the standard and no ISOBUS data dictionary entries.

To use another rule set, pass it to `LoadRuleSet`.

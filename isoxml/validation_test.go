package isoxml_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// testRules uses every attribute type and rule property of the rule file
// format on three elements.
const testRules = `{
	"typeFormats": {"oid": {"regex": "\\d+", "min": 1, "max": 100}},
	"taskdata": {
		"ROOT": {"name": "Root", "attrib": {
			"S": {"name": "label", "type": "string", "maxlength": 3, "required": false},
			"L": {"name": "code", "type": "string", "length": "2", "required": false},
			"I": {"name": "rootId", "type": "id", "required": true},
			"R": {"name": "itemIdRef", "type": "idref", "ref": ["ITM"], "required": false},
			"H": {"name": "bytes", "type": "hex", "maxbytes": 2, "required": false},
			"D": {"name": "ddi", "type": "ddi", "required": false},
			"N": {"name": "number", "type": "long", "min": -5, "max": 5, "required": false},
			"U": {"name": "unsigned", "type": "ulong", "required": false},
			"W": {"name": "short", "type": "ushort", "required": false},
			"B": {"name": "small", "type": "byte", "required": false},
			"F": {"name": "fraction", "type": "double", "min": 0, "max": 1, "required": false},
			"C": {"name": "decimal", "type": "decimal", "min": 0, "max": 1, "required": false},
			"T": {"name": "time", "type": "datetime", "required": false},
			"E": {"name": "kind", "type": "enum", "values": [null, "ONE", "TWO"], "required": false}
		}, "content": {"ITM": {"min": 1, "max": 2}, "OBJ": {}}},
		"ITM": {"name": "Item", "attrib": {"A": {"name": "itemId", "type": "id", "required": true}}},
		"OBJ": {"name": "Object", "attrib": {
			"A": {"name": "objectNumber", "type": "oid", "required": true},
			"B": {"name": "parentNumber", "type": "oidref", "ref": ["OBJ"], "required": false}
		}}
	},
	"logdata": {
		"TIM": {"name": "Time", "attrib": {"A": {"name": "start", "type": "datetime", "required": true}}}
	},
	"linklist": {}
}`

func loadTestRules(t *testing.T) *isoxml.RuleSet {
	t.Helper()
	rs, err := isoxml.LoadRuleSet(strings.NewReader(testRules))
	require.NoError(t, err)
	return rs
}

type ruleHit struct {
	Rule     isoxml.Rule
	Severity isoxml.Severity
}

func hits(findings []isoxml.Finding) []ruleHit {
	out := []ruleHit{}
	for i := range findings {
		out = append(out, ruleHit{findings[i].Rule, findings[i].Severity})
	}
	return out
}

func validateTestXML(t *testing.T, rs *isoxml.RuleSet, doc string) []isoxml.Finding {
	t.Helper()
	findings, err := rs.ValidateXML(isoxml.RuleSectionTaskData, "TEST.XML", strings.NewReader(doc))
	require.NoError(t, err)
	return findings
}

var (
	warnSev = isoxml.SeverityWarning
	errSev  = isoxml.SeverityError
)

func TestValidateXML_AttributeRules(t *testing.T) {
	rs := loadTestRules(t)
	tests := []struct {
		key, value string
		want       []ruleHit
	}{
		{"S", "abc", nil},
		{"S", "abcd", []ruleHit{{isoxml.RuleAttributeTooLong, warnSev}}},
		{"S", "äöü", nil}, // counted in characters, not bytes
		{"S", "😀😀", []ruleHit{{isoxml.RuleAttributeTooLong, warnSev}}}, // UTF-16 code units, as Java counts
		{"L", "ab", nil},
		{"L", "a", []ruleHit{{isoxml.RuleAttributeLength, warnSev}}},
		{"I", "ROT_1", []ruleHit{{isoxml.RuleAttributeFormat, warnSev}}},
		{"I", "ROT-1", nil},
		{"R", "ITM1", nil},
		{"R", "ITM9", []ruleHit{{isoxml.RuleReferenceUnresolved, errSev}}},
		{"R", "ROT1", []ruleHit{{isoxml.RuleReferenceTarget, errSev}}},
		{"R", "", []ruleHit{{isoxml.RuleAttributeFormat, warnSev}, {isoxml.RuleReferenceUnresolved, errSev}}},
		{"H", "0aFF", nil},
		{"H", "", nil},
		{"H", "0a0b0c", []ruleHit{{isoxml.RuleAttributeTooLong, warnSev}}},
		{"H", "abc", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"H", "zz", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"D", "FFFE", nil},
		{"D", "ffff", []ruleHit{{isoxml.RuleAttributeRange, errSev}}},
		{"D", "-1", []ruleHit{{isoxml.RuleAttributeRange, errSev}}},
		{"D", "0x1", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"N", "+5", nil},
		{"N", "6", []ruleHit{{isoxml.RuleAttributeRange, warnSev}}},
		{"N", "2147483648", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"N", " 1", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"N", "1.0", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"U", "4294967294", nil},
		{"U", "4294967295", []ruleHit{{isoxml.RuleAttributeRange, warnSev}}},
		{"U", "-1", []ruleHit{{isoxml.RuleAttributeRange, warnSev}}},
		{"U", "99999999999999999999", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"W", "65536", []ruleHit{{isoxml.RuleAttributeRange, warnSev}}},
		{"B", "254", nil},
		{"B", "255", []ruleHit{{isoxml.RuleAttributeRange, warnSev}}},
		{"F", "1e-1", nil},
		{"F", " 0.5 ", nil},
		{"F", "NaN", nil},
		{"F", "1.5", []ruleHit{{isoxml.RuleAttributeRange, warnSev}}},
		{"F", "Infinity", []ruleHit{{isoxml.RuleAttributeRange, warnSev}}},
		{"F", "1e999", []ruleHit{{isoxml.RuleAttributeRange, warnSev}}},
		{"F", "abc", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"C", "0.5f", nil},
		{"C", "1,5", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"T", "2024-02-29T10:00:00Z", nil},
		{"T", "2023-02-29T10:00:00", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"E", "1", nil},
		{"E", "0", []ruleHit{{isoxml.RuleAttributeEnum, errSev}}},
		{"E", "3", []ruleHit{{isoxml.RuleAttributeEnum, errSev}}},
		{"E", "-1", []ruleHit{{isoxml.RuleAttributeRange, errSev}}},
		{"E", "128", []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}},
		{"X", "1", []ruleHit{{isoxml.RuleAttributeUnknown, warnSev}}},
	}
	for _, tt := range tests {
		t.Run(tt.key+"="+tt.value, func(t *testing.T) {
			attrs := map[string]string{"I": "ROT1", tt.key: tt.value}
			var b strings.Builder
			for _, k := range slices.Sorted(mapsKeys(attrs)) {
				fmt.Fprintf(&b, ` %s="%s"`, k, attrs[k])
			}
			doc := `<ROOT` + b.String() + `><ITM A="ITM1"/></ROOT>`
			var got []isoxml.Finding
			for _, f := range validateTestXML(t, rs, doc) {
				if f.Location.Attribute == tt.key {
					got = append(got, f)
				}
			}
			want := tt.want
			if want == nil {
				want = []ruleHit{}
			}
			assert.Equal(t, want, hits(got))
		})
	}
}

func mapsKeys(m map[string]string) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func TestValidateXML_MissingAttribute(t *testing.T) {
	findings := validateTestXML(t, loadTestRules(t), `<ROOT><ITM A="ITM1"/></ROOT>`)
	require.Len(t, findings, 1)
	assert.Equal(t, isoxml.Finding{
		Rule:     isoxml.RuleAttributeMissing,
		Severity: isoxml.SeverityError,
		Location: isoxml.Location{
			File: "TEST.XML", Line: 1,
			Elements:  []isoxml.LocationElement{{Tag: "ROOT", Label: "Root"}},
			Attribute: "I", AttributeName: "rootId", AttributeType: "id",
		},
		Message: "Missing attribute",
	}, findings[0])
	assert.Equal(t, "ROOT(Root).rootId(id): Missing attribute", findings[0].String())
}

func TestValidateXML_ObjectIDs(t *testing.T) {
	findings := validateTestXML(t, loadTestRules(t), `<ROOT I="ROT1"><ITM A="ITM1"/>
		<OBJ A="1"/>
		<OBJ A="0" B="1"/>
		<OBJ A="101" B="7"/>
		<OBJ A="x" B="y"/>
	</ROOT>`)
	got := []string{}
	for _, f := range findings {
		got = append(got, f.Severity.String()+" "+f.String())
	}
	// The type's bounds come from typeFormats; a reference resolves among the
	// children of any enclosing element.
	assert.Equal(t, []string{
		"warning ROOT(ROT1).OBJ(0).objectNumber(oid): Attribute value out of range",
		"warning ROOT(ROT1).OBJ(101).objectNumber(oid): Attribute value out of range",
		"error ROOT(ROT1).OBJ(101).parentNumber(oidref): Couldn't find object reference '7'",
		"error ROOT(ROT1).OBJ(Object).objectNumber(oid): Invalid attribute type",
		"error ROOT(ROT1).OBJ(Object).parentNumber(oidref): Invalid attribute type",
		"error ROOT(ROT1).OBJ(Object).parentNumber(oidref): Couldn't find object reference '0'",
	}, got)
}

func TestValidateXML_ContentAndUnknownElements(t *testing.T) {
	rs := loadTestRules(t)
	tests := []struct {
		name string
		doc  string
		want []string
	}{
		{"too few", `<ROOT I="ROT1"/>`, []string{"ROOT(ROT1): Contains less than 1 elements of ITM"}},
		{"too many", `<ROOT I="ROT1"><ITM A="ITM1"/><ITM A="ITM2"/><ITM A="ITM3"/></ROOT>`,
			[]string{"ROOT(ROT1): Must not contain more than 2 elements of ITM"}},
		{"unexpected known element", `<ROOT I="ROT1"><ITM A="ITM1"><ITM A="ITM2"/></ITM></ROOT>`, nil},
		{"unknown element", `<ROOT I="ROT1"><ITM A="ITM1"/><P1_X Z="1"><ITM/></P1_X></ROOT>`, []string{
			"ROOT(ROT1): Unknown element: P1_X",
			"ROOT(ROT1).P1_X(null): Unknown element",
			"ROOT(ROT1).P1_X(null).Z(unknown): Unknown attribute",
			"ROOT(ROT1).P1_X(null).ITM(Item).itemId(id): Missing attribute",
		}},
		{"unexpected child of a known element", `<ROOT I="ROT1"><ITM A="ITM1"/><ROOT I="ROT2"><ITM A="ITM2"/></ROOT></ROOT>`,
			[]string{"ROOT(ROT1): Unknown element: ROOT"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := []string{}
			for _, f := range validateTestXML(t, rs, tt.doc) {
				got = append(got, f.String())
			}
			want := tt.want
			if want == nil {
				want = []string{}
			}
			assert.Equal(t, want, got)
		})
	}
}

func TestValidateXML_StableOrder(t *testing.T) {
	rs := loadTestRules(t)
	doc := `<ROOT X="1" S="abcd" N="9" I="ROT1"><P1_Z/><OBJ A="0"/><P1_Y/></ROOT>`
	first := validateTestXML(t, rs, doc)
	// Element by element in document order; per element: attributes by XML
	// name, unknown attributes, content.
	got := []string{}
	for _, f := range first {
		got = append(got, f.String())
	}
	assert.Equal(t, []string{
		"ROOT(ROT1).number(long): Attribute value out of range",
		"ROOT(ROT1).label(string): Attribute value is too long",
		"ROOT(ROT1).X(unknown): Unknown attribute",
		"ROOT(ROT1): Contains less than 1 elements of ITM",
		"ROOT(ROT1): Unknown element: P1_Z",
		"ROOT(ROT1): Unknown element: P1_Y",
		"ROOT(ROT1).P1_Z(null): Unknown element",
		"ROOT(ROT1).OBJ(0).objectNumber(oid): Attribute value out of range",
		"ROOT(ROT1).P1_Y(null): Unknown element",
	}, got)
	for range 20 {
		again := validateTestXML(t, rs, doc)
		assert.Equal(t, first, again)
	}
}

func TestValidateXML_LogDataAcceptsEmptyValues(t *testing.T) {
	rs := loadTestRules(t)
	findings, err := rs.ValidateXML(isoxml.RuleSectionLogData, "TLG00001.XML", strings.NewReader(`<TIM A=""/>`))
	require.NoError(t, err)
	assert.Empty(t, findings)

	findings, err = rs.ValidateXML(isoxml.RuleSectionLogData, "TLG00001.XML", strings.NewReader(`<TIM A="x"/>`))
	require.NoError(t, err)
	assert.Equal(t, []ruleHit{{isoxml.RuleAttributeInvalid, errSev}}, hits(findings))
}

func TestValidateXML_Malformed(t *testing.T) {
	rs := loadTestRules(t)
	for _, doc := range []string{`<ROOT I="ROT1">`, `<ROOT I="ROT1"></ITM>`, `<ROOT/><ROOT/>`, ``, `<ROOT I="&x;"/>`,
		`<?xml version="1.0" encoding="EBCDIC"?><ROOT/>`} {
		findings := validateTestXML(t, rs, doc)
		assert.Equal(t, []ruleHit{{isoxml.RuleXMLMalformed, isoxml.SeverityFatal}}, hits(findings), doc)
	}
}

func TestValidateXML_RejectsWhatJavaRejects(t *testing.T) {
	rs := loadTestRules(t)
	deep := `<ROOT I="ROT1">` + strings.Repeat("<OBJ A=\"1\">", 64) + strings.Repeat("</OBJ>", 64) + `</ROOT>`
	for name, doc := range map[string]string{
		"duplicate attribute":  `<ROOT I="ROT1" I="ROT2"><ITM A="ITM1"/></ROOT>`,
		"text before the root": `junk<ROOT I="ROT1"><ITM A="ITM1"/></ROOT>`,
		"text after the root":  `<ROOT I="ROT1"><ITM A="ITM1"/></ROOT>trailing`,
		"nested too deep":      deep,
	} {
		findings := validateTestXML(t, rs, doc)
		assert.Equal(t, []ruleHit{{isoxml.RuleXMLMalformed, isoxml.SeverityFatal}}, hits(findings), name)
	}
	ok := `<?xml version="1.0"?>` + "\n<!-- c -->\n" + `<ROOT I="ROT1">` + strings.Repeat("<OBJ A=\"1\">", 62) +
		strings.Repeat("</OBJ>", 62) + "<ITM A=\"ITM1\"/></ROOT>\n"
	assert.NotContains(t, hits(validateTestXML(t, rs, ok)), ruleHit{isoxml.RuleXMLMalformed, isoxml.SeverityFatal})
}

func TestValidateXML_UnknownSection(t *testing.T) {
	_, err := loadTestRules(t).ValidateXML("other", "X.XML", strings.NewReader(`<X/>`))
	assert.ErrorIs(t, err, isoxml.ErrInvalidRuleSet)
}

// The java columns were produced with OffsetDateTime.parse, falling back to
// LocalDateTime.parse, and with Double.parseDouble on Corretto 17.
func TestValidateXML_ParsesValuesLikeJava(t *testing.T) {
	dateTimes := []struct {
		value string
		java  bool
	}{
		{"2024-01-01T10:00:00", true},
		{"2024-01-01T10:00", true},
		{"2024-01-01T10", false},
		{"2024-01-01t10:00:00z", true},
		{"2024-01-01T10:00:00.", true},
		{"2024-01-01T10:00:00.1234567891", false},
		{"2024-01-01T10:00:00.123456789", true},
		{"2024-01-01T10:00:00+01", true},
		{"2024-01-01T10:00:00+0100", false},
		{"2024-01-01T10:00:00+01:00", true},
		{"2024-01-01T10:00:00+01:00:30", true},
		{"2024-01-01T10:00:00+19:00", false},
		{"2024-01-01T10:00:00+18:00", true},
		{"2024-01-01T10:00:00-00:00", true},
		{"2024-02-29T10:00:00", true},
		{"2023-02-29T10:00:00", false},
		{"2024-04-31T10:00:00", false},
		{"2024-01-01T24:00:00", false},
		{"2024-01-01T23:59:60", false},
		{"+2024-01-01T10:00:00", false},
		{"12024-01-01T10:00:00", false},
		{"+12024-01-01T10:00:00", true},
		{"2024-1-01T10:00:00", false},
		{"2024-01-01 10:00:00", false},
		{" 2024-01-01T10:00:00", false},
		{"2024-01-01T10:00:00Z[UTC]", false},
		{"0000-01-01T00:00:00", true},
		{"2024-01-01T10:00:00+01:0", false},
		{"2024-01-01T10:00:00+1:00", false},
		{"2024-01-01T10:00:00+01:60", false},
		{"2024-01-01T10:00:00+18:01", false},
	}

	doubles := []struct {
		value string
		java  bool
	}{
		{"1", true},
		{" 1 ", true},
		{"1.", true},
		{"._", false},
		{"\t.5", true},
		{"1e5", true},
		{"1E+5", true},
		{"1e", false},
		{"1f", true},
		{"1.5D", true},
		{"NaN", true},
		{"-Infinity", true},
		{"+NaN", true},
		{"inf", false},
		{"Infinity", true},
		{"0x1p3", true},
		{"0x1.8P1", true},
		{"0x1", false},
		{"0x1p3f", true},
		{"1_0", false},
		{"1d5", false},
		{"0x.8p1", true},
		{"1e5f", true},
		{".e1", false},
		{"", false},
	}

	rs := loadTestRules(t)
	check := func(key, value string) bool {
		attr := map[string]string{"T": "time", "F": "fraction"}[key]
		var b strings.Builder
		require.NoError(t, xmlEscape(&b, value))
		for _, f := range validateTestXML(t, rs, `<ROOT I="ROT1" `+key+`="`+b.String()+`"><ITM A="ITM1"/></ROOT>`) {
			if f.Location.AttributeName == attr && f.Rule == isoxml.RuleAttributeInvalid {
				return false
			}
		}
		return true
	}
	for _, tt := range dateTimes {
		assert.Equal(t, tt.java, check("T", tt.value), "datetime %q", tt.value)
	}
	for _, tt := range doubles {
		assert.Equal(t, tt.java, check("F", tt.value), "double %q", tt.value)
	}
}

func xmlEscape(b *strings.Builder, s string) error {
	for _, r := range s {
		if r == '\t' {
			b.WriteString("&#9;")
			continue
		}
		if _, err := b.WriteRune(r); err != nil {
			return err
		}
	}
	return nil
}

const minimalRoot = `<ISO11783_TaskData VersionMajor="4" VersionMinor="3" ManagementSoftwareManufacturer="M" ` +
	`ManagementSoftwareVersion="1" DataTransferOrigin="1">`

func TestValidateTaskDataSet_FileFindings(t *testing.T) {
	rs := isoxml.DefaultRuleSet()
	tests := []struct {
		name   string
		fsys   fstest.MapFS
		opts   []isoxml.ValidateOption
		want   []string
		strict bool
	}{
		{"no TASKDATA.XML", fstest.MapFS{"OTHER.XML": {Data: []byte("<X/>")}}, nil,
			[]string{"fatal file.missing TASKDATA.XML: Couldn't find TASKDATA.XML"}, true},
		{"malformed TASKDATA.XML", fstest.MapFS{"TASKDATA.XML": {Data: []byte(minimalRoot + "<CTR>")}}, nil,
			[]string{"fatal xml.malformed TASKDATA.XML"}, false},
		{"missing external file", fstest.MapFS{"TASKDATA.XML": {Data: []byte(minimalRoot +
			`<XFR A="CTR00001" B="1"/><CTR A="CTR1"/></ISO11783_TaskData>`)}},
			[]isoxml.ValidateOption{isoxml.WithIOToolScope()},
			[]string{
				"error attribute.missing ISO11783_TaskData(ISO11783_TaskData).CTR(CTR1).customerLastName(string): Missing attribute",
				"fatal file.missing CTR00001.XML: Couldn't find CTR00001.XML",
			}, true},
		{"announced link list missing", fstest.MapFS{"TASKDATA.XML": {Data: []byte(minimalRoot +
			`<AFE A="LINKLIST.XML" B="1" C="1" D="1"/></ISO11783_TaskData>`)}}, nil,
			[]string{"error file.missing LINKLIST.XML: Couldn't find LINKLIST.XML"}, true},
		{"announced link list missing, IO-Tool scope", fstest.MapFS{"TASKDATA.XML": {Data: []byte(minimalRoot +
			`<AFE A="LINKLIST.XML" B="1" C="1" D="1"/></ISO11783_TaskData>`)}},
			[]isoxml.ValidateOption{isoxml.WithIOToolScope()}, []string{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			findings, err := rs.ValidateTaskDataSet(tt.fsys, tt.opts...)
			require.NoError(t, err)
			got := []string{}
			for _, f := range findings {
				s := f.Severity.String() + " " + string(f.Rule) + " " + f.String()
				if !tt.strict {
					s = f.Severity.String() + " " + string(f.Rule) + " " + f.Location.File
				}
				got = append(got, s)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestValidateTaskDataSet_RootContentIncludesExternalFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"TASKDATA.XML": {Data: []byte(minimalRoot + `<TCC A="A00086000AE00012" B="TC" C="4" D="1" E="1" F="1" G="1"/>` +
			`<XFR A="CTR00001" B="1"/></ISO11783_TaskData>`)},
		"CTR00001.XML": {Data: []byte(`<XFC><TCC A="A00086000AE00012" B="TC" C="4" D="1" E="1" F="1" G="1"/><P1_X/></XFC>`)},
	}
	findings, err := isoxml.DefaultRuleSet().ValidateTaskDataSet(fsys, isoxml.WithIOToolScope())
	require.NoError(t, err)
	got := []string{}
	for _, f := range findings {
		got = append(got, f.String())
	}
	assert.Equal(t, []string{
		"ISO11783_TaskData(ISO11783_TaskData): Must not contain more than 1 elements of TCC",
		"ISO11783_TaskData(ISO11783_TaskData): Unknown element: P1_X",
		"XFC(ExternalFileContents).P1_X(null): Unknown element",
	}, got)
}

func TestValidateTaskDataSet_TimeLogHeaders(t *testing.T) {
	fsys := fstest.MapFS{
		"TASKDATA.XML": {Data: []byte(minimalRoot + `<TSK A="TSK1" G="1">` +
			`<TLG A="TLG00001" C="1"/><TLG A="TLG00002" C="1"/><TLG A="TLG00003" C="1"/></TSK>` +
			`<XFR A="TASK2" B="1"/></ISO11783_TaskData>`)},
		"TLG00001.XML": {Data: []byte(`<TIM A="" D="4"><PTN A="" B="" D=""/><DLV A="0001" B="" C="DET9"/></TIM>`)},
		"TASK2.XML":    {Data: []byte(`<XFC><TSK A="TSK2" G="1"><TLG A="TLG00001" C="1"/></TSK></XFC>`)},
		"TLG00003.XML": {Data: []byte(`<TIM A="" D="4">`)},
	}
	rs := isoxml.DefaultRuleSet()
	findings, err := rs.ValidateTaskDataSet(fsys)
	require.NoError(t, err)
	got := []string{}
	for _, f := range findings {
		got = append(got, f.Severity.String()+" "+string(f.Rule)+" "+f.Location.File)
	}
	assert.Equal(t, []string{
		"error reference.unresolved TLG00001.XML",
		"error file.missing TLG00002.XML",
		"error xml.malformed TLG00003.XML",
	}, got)

	findings, err = rs.ValidateTaskDataSet(fsys, isoxml.WithIOToolScope())
	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestValidateTaskDataSet_ReferenceTargetOnlyInFullScope(t *testing.T) {
	fsys := fstest.MapFS{"TASKDATA.XML": {Data: []byte(minimalRoot +
		`<CTR A="CTR1" B="Example"/><FRM A="FRM1" B="Farm" I="FRM1"/></ISO11783_TaskData>`)}}
	rs := isoxml.DefaultRuleSet()
	findings, err := rs.ValidateTaskDataSet(fsys)
	require.NoError(t, err)
	require.Len(t, findings, 1)
	assert.Equal(t, isoxml.RuleReferenceTarget, findings[0].Rule)
	assert.Equal(t, "Reference 'FRM1' points to FRM, expected CTR", findings[0].Message)

	findings, err = rs.ValidateTaskDataSet(fsys, isoxml.WithIOToolScope())
	require.NoError(t, err)
	assert.Empty(t, findings)
}

func TestValidateTaskDataSet_SizeLimit(t *testing.T) {
	fsys := fstest.MapFS{"TASKDATA.XML": {Data: []byte(minimalRoot + `</ISO11783_TaskData>`)}}
	_, err := isoxml.DefaultRuleSet().ValidateTaskDataSet(fsys, isoxml.WithValidationMaxXMLBytes(10))
	assert.ErrorIs(t, err, isoxml.ErrSetTooLarge)
}

func TestValidateTaskDataSetZip_NotAZip(t *testing.T) {
	findings, err := isoxml.DefaultRuleSet().ValidateTaskDataSetZip(strings.NewReader("no zip"), 6)
	require.NoError(t, err)
	assert.Equal(t, []ruleHit{{isoxml.RuleFileMissing, isoxml.SeverityFatal}}, hits(findings))
}

func TestValidateTaskDataSetDir_EmptyPath(t *testing.T) {
	_, err := isoxml.DefaultRuleSet().ValidateTaskDataSetDir("")
	assert.ErrorIs(t, err, isoxml.ErrFilePathEmpty)
}

func TestValidateTaskDataSet_StableOrder(t *testing.T) {
	rs := isoxml.DefaultRuleSet()
	first, err := rs.ValidateTaskDataSetDir("../testdata/validation/synthetic-rule-violations")
	require.NoError(t, err)
	require.NotEmpty(t, first)
	for range 20 {
		again, err := rs.ValidateTaskDataSetDir("../testdata/validation/synthetic-rule-violations")
		require.NoError(t, err)
		require.Equal(t, first, again)
	}
	// File by file, then element by element in document order.
	files := []string{}
	lastLine := map[string]int{}
	for _, f := range first {
		if len(files) == 0 || files[len(files)-1] != f.Location.File {
			assert.NotContains(t, files, f.Location.File, "files are not interleaved")
			files = append(files, f.Location.File)
		}
		assert.GreaterOrEqual(t, f.Location.Line, lastLine[f.Location.File], f.String())
		lastLine[f.Location.File] = f.Location.Line
	}
	assert.Equal(t, []string{"TASKDATA.XML", "CTP00001.XML", "MISSING1.XML", "LINKLIST.XML"}, files)
}

func TestSeverity_Text(t *testing.T) {
	b, err := json.Marshal(map[string]isoxml.Severity{"a": isoxml.SeverityWarning, "b": isoxml.SeverityError,
		"c": isoxml.SeverityFatal})
	require.NoError(t, err)
	assert.JSONEq(t, `{"a":"warning","b":"error","c":"fatal"}`, string(b))
	assert.Equal(t, "Severity(0)", isoxml.Severity(0).String())
}

// ruleFileSHA256 is the checksum recorded in isoxml/rules/README.md.
const ruleFileSHA256 = "61abe85131b302839713b6e45ad060a5bb060b9b3ca2df175e81de27f1155599"

func TestDefaultRuleSet_IsTheRecordedFile(t *testing.T) {
	data, err := os.ReadFile("rules/isoxml.json")
	require.NoError(t, err)
	sum := sha256.Sum256(data)
	assert.Equal(t, ruleFileSHA256, hex.EncodeToString(sum[:]))
	assert.NotNil(t, isoxml.DefaultRuleSet())
}

// supportedRuleKinds are the rule kinds this package applies, keyed as
// "section property", "attribute <property>", "type <name>" and
// "content <property>".
var supportedRuleKinds = map[string]bool{
	"section typeFormats": true, "section taskdata": true, "section logdata": true, "section linklist": true,
	"element name": true, "element attrib": true, "element content": true,
	"attribute name": true, "attribute type": true, "attribute required": true, "attribute min": true,
	"attribute max": true, "attribute length": true, "attribute maxlength": true, "attribute maxbytes": true,
	"attribute values": true, "attribute ref": true,
	"content min": true, "content max": true,
	"typeFormat min": true, "typeFormat max": true,
	"type string": true, "type id": true, "type idref": true, "type oid": true, "type oidref": true,
	"type hex": true, "type ddi": true, "type long": true, "type ulong": true, "type ushort": true,
	"type byte": true, "type double": true, "type decimal": true, "type datetime": true, "type enum": true,
}

// unsupportedRuleKinds are accepted in a rule file but not applied.
var unsupportedRuleKinds = map[string]string{
	"typeFormat regex": "values are checked by parsing them, as IO-Tool's Java validator does; " +
		"the long, double and decimal patterns are not even valid regular expressions",
}

func TestRuleSet_EveryRuleKindIsSupported(t *testing.T) {
	data, err := os.ReadFile("rules/isoxml.json")
	require.NoError(t, err)
	var file map[string]map[string]map[string]any
	require.NoError(t, json.Unmarshal(data, &file))
	kinds := ruleKinds(file)
	found := slices.Collect(func(yield func(string) bool) {
		for k := range kinds {
			if !yield(k) {
				return
			}
		}
	})
	sort.Strings(found)
	for _, kind := range found {
		_, unsupported := unsupportedRuleKinds[kind]
		assert.True(t, supportedRuleKinds[kind] || unsupported, "rule kind %q is neither supported nor listed as unsupported", kind)
	}
	for kind := range unsupportedRuleKinds {
		assert.Contains(t, found, kind, "listed unsupported kind does not occur")
	}
}

// ruleKinds lists the sections, properties and attribute types a rule file
// uses, in the notation of supportedRuleKinds.
func ruleKinds(file map[string]map[string]map[string]any) map[string]bool {
	kinds := map[string]bool{}
	for section, entries := range file {
		kinds["section "+section] = true
		for _, entry := range entries {
			if section == "typeFormats" {
				for prop := range entry {
					kinds["typeFormat "+prop] = true
				}
				continue
			}
			for prop := range entry {
				kinds["element "+prop] = true
			}
			attrib, _ := entry["attrib"].(map[string]any)
			for _, a := range attrib {
				for prop, v := range a.(map[string]any) {
					kinds["attribute "+prop] = true
					if prop == "type" {
						kinds["type "+v.(string)] = true
					}
				}
			}
			content, _ := entry["content"].(map[string]any)
			for _, c := range content {
				for prop := range c.(map[string]any) {
					kinds["content "+prop] = true
				}
			}
		}
	}
	return kinds
}

func TestLoadRuleSet_RejectsUnknownRules(t *testing.T) {
	tests := map[string]string{
		"unknown section": `{"other": {}}`,
		"unknown type":    `{"taskdata": {"A": {"name": "A", "attrib": {"B": {"name": "b", "type": "uuid", "required": true}}}}}`,
		"unknown property": `{"taskdata": {"A": {"name": "A", "attrib": {"B": ` +
			`{"name": "b", "type": "string", "pattern": "x", "required": true}}}}}`,
		"min on string":     `{"taskdata": {"A": {"name": "A", "attrib": {"B": {"name": "b", "type": "string", "min": 1, "required": true}}}}}`,
		"ref on id":         `{"taskdata": {"A": {"name": "A", "attrib": {"B": {"name": "b", "type": "id", "ref": ["A"], "required": true}}}}}`,
		"enum without list": `{"taskdata": {"A": {"name": "A", "attrib": {"B": {"name": "b", "type": "enum", "required": true}}}}}`,
		"no required flag":  `{"taskdata": {"A": {"name": "A", "attrib": {"B": {"name": "b", "type": "string"}}}}}`,
		"content property":  `{"taskdata": {"A": {"name": "A", "attrib": {}, "content": {"B": {"exactly": 1}}}}}`,
		"typeFormat bounds": `{"typeFormats": {"string": {"regex": ".+", "min": 1}}}`,
		"typeFormat type":   `{"typeFormats": {"uuid": {"regex": ".+"}}}`,
		"not a number": `{"taskdata": {"A": {"name": "A", "attrib": {"B": ` +
			`{"name": "b", "type": "string", "maxlength": "x", "required": true}}}}}`,
		"not JSON": `{`,
	}
	for name, file := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := isoxml.LoadRuleSet(strings.NewReader(file))
			assert.ErrorIs(t, err, isoxml.ErrInvalidRuleSet)
		})
	}
}

package isoxml_test

import (
	"encoding/xml"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// TestModel_ElementTypesKeepTheirXML checks that every element type of the
// model decodes and encodes itself, so that unknown content and the
// presence of attributes survive a round trip.
func TestModel_ElementTypesKeepTheirXML(t *testing.T) {
	marshaler := reflect.TypeFor[xml.Marshaler]()
	unmarshaler := reflect.TypeFor[xml.Unmarshaler]()
	seen := map[reflect.Type]bool{}
	var visit func(reflect.Type)
	visit = func(typ reflect.Type) {
		for typ.Kind() == reflect.Slice || typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct || typ == reflect.TypeFor[xml.Name]() || seen[typ] {
			return
		}
		seen[typ] = true
		assert.True(t, reflect.PointerTo(typ).Implements(marshaler), "%s lacks MarshalXML", typ)
		assert.True(t, reflect.PointerTo(typ).Implements(unmarshaler), "%s lacks UnmarshalXML", typ)
		_, ok := typ.FieldByName("node")
		assert.True(t, ok, "%s lacks the node field", typ)
		for i := range typ.NumField() {
			if typ.Field(i).IsExported() {
				visit(typ.Field(i).Type)
			}
		}
	}
	for _, root := range []reflect.Type{
		reflect.TypeFor[isoxml.ISO11783TaskData](), reflect.TypeFor[isoxml.ExternalFileContents](), reflect.TypeFor[isoxml.ISO11783LinkList](),
	} {
		visit(root)
	}
	assert.Len(t, seen, 57)
}

const unknownContentDoc = `<?xml version="1.0" encoding="UTF-8"?>
<ISO11783_TaskData xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"
 xsi:noNamespaceSchemaLocation="ISO11783_TaskFile_V4-3.xsd" VersionMajor="4" VersionMinor="3"
 ManagementSoftwareManufacturer="m" ManagementSoftwareVersion="1" DataTransferOrigin="1" P094_XML_VERSION="1">
 <PGP A="PGP1" B="Seed"/>
 <TSK A="TSK1" G="1" H="0" P231_createdBy="x">
  <P231_ExtendedPar A="1"><P231_Inner B="&amp;2">text</P231_Inner></P231_ExtendedPar>
  <TLG A="TLG00001" C="1"/>
 </TSK>
 <CLD A="CLD1" B="0"><CRG A="0" B="10" C="0"/></CLD>
</ISO11783_TaskData>`

// TestModel_KeepsUnknownContentAndAttributePresence reads a document with
// proprietary attributes and elements, explicit zeros and absent
// attributes, and writes it back with the same canonical form.
func TestModel_KeepsUnknownContentAndAttributePresence(t *testing.T) {
	td, err := isoxml.UnmarshalTaskData([]byte(unknownContentDoc))
	require.NoError(t, err)
	out, err := isoxml.MarshalTaskData(td)
	require.NoError(t, err)
	assert.Equal(t, canonicalString(t, unknownContentDoc), canonical(t, out))
	s := string(out)
	assert.Contains(t, s, `xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:noNamespaceSchemaLocation="ISO11783_TaskFile_V4-3.xsd"`)
	assert.Contains(t, s, `<PGP A="PGP1" B="Seed"></PGP>`, "the absent C stays absent")
	assert.Contains(t, s, `H="0"`, "the explicit zero stays")
	assert.Contains(t, s, `<P231_Inner B="&amp;2">text</P231_Inner>`)

	again, err := isoxml.UnmarshalTaskData(out)
	require.NoError(t, err)
	assert.Equal(t, td, again)

	// A value set in code is written whatever the file said.
	td.ProductGroup[0].ProductGroupType = isoxml.ProductGroupTypeCropType
	td.Task[0].DefaultTreatmentZoneCode = 0
	td.Task[0].OutOfFieldTreatmentZoneCode = 2
	out, err = isoxml.MarshalTaskData(td)
	require.NoError(t, err)
	assert.Contains(t, string(out), `<PGP A="PGP1" B="Seed" C="2">`)
	assert.Contains(t, string(out), `H="0" J="2"`, "an explicit zero stays even when set again")
}

func TestModel_ElementsBuiltInCodeFollowTheirTags(t *testing.T) {
	out, err := isoxml.MarshalTaskData(&isoxml.ISO11783TaskData{VersionMajorAttr: "4",
		ProductGroup: []*isoxml.ProductGroup{{ProductGroupId: "PGP1"}},
		Task:         []*isoxml.Task{{TaskId: "TSK1", TaskStatus: isoxml.TaskStatusPlanned}}})
	require.NoError(t, err)
	assert.Contains(t, string(out), `<PGP A="PGP1" B="" C=""></PGP>`)
	assert.Contains(t, string(out), `<TSK A="TSK1" G="1"></TSK>`)
	assert.True(t, strings.HasPrefix(string(out), xml.Header+`<ISO11783_TaskData VersionMajor="4" VersionMinor=""`))
}

func TestModel_DecodeErrorsMatchEncodingXML(t *testing.T) {
	_, err := isoxml.UnmarshalTaskData([]byte(`<ISO11783_TaskData><TSK A="TSK1" G="1" H="x"/></ISO11783_TaskData>`))
	require.ErrorIs(t, err, isoxml.ErrParsingXML)
	assert.ErrorContains(t, err, `strconv.ParseUint: parsing "x": invalid syntax`)

	_, err = isoxml.UnmarshalTaskData([]byte(`<ISO11783LinkList/>`))
	assert.ErrorContains(t, err, "expected element type <ISO11783_TaskData> but have <ISO11783LinkList>")

	_, err = isoxml.UnmarshalTaskData([]byte(`<ISO11783_TaskData><TSK A="TSK1">`))
	assert.ErrorContains(t, err, "unexpected EOF")
}

// TestModel_KeepsEmptyNumbers writes a number attribute that was present
// but empty back empty, not as 0, until it is set.
func TestModel_KeepsEmptyNumbers(t *testing.T) {
	const doc = `<ISO11783_TaskData VersionMajor="4"><TSK A="TSK1" G="1" H=""/><PFD A="PFD1" C="F" D=""/></ISO11783_TaskData>`
	td, err := isoxml.UnmarshalTaskData([]byte(doc))
	require.NoError(t, err)
	out, err := isoxml.MarshalTaskData(td)
	require.NoError(t, err)
	assert.Equal(t, canonicalString(t, doc), canonical(t, out))
	assert.Contains(t, string(out), `<TSK A="TSK1" G="1" H="">`)

	td.Task[0].DefaultTreatmentZoneCode = 3
	out, err = isoxml.MarshalTaskData(td)
	require.NoError(t, err)
	assert.Contains(t, string(out), `<TSK A="TSK1" G="1" H="3">`)
}

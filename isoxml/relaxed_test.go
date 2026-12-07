package isoxml_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// brokenAttrsTaskData has a DVP whose scale (xs:decimal) and a DPD whose
// trigger methods (a byte) do not parse, and an external file with a
// device element whose number does not parse.
const brokenAttrsTaskData = `<?xml version="1.0" encoding="UTF-8"?>
<ISO11783_TaskData VersionMajor="4" VersionMinor="3" ManagementSoftwareManufacturer="m" DataTransferOrigin="1">
<DVC A="DVC1" D="A00086000DF95501" F="00" G="FF000000006F6E">
<DET A="DET1" B="1" C="1" E="0" F="0"/>
<DPD A="2" B="0001" C="1" D="abc"/>
<DVP A="3" B="0" C="abc" D="0"/>
</DVC>
<XFR A="CTR00001" B="1"/>
</ISO11783_TaskData>`

const brokenAttrsExternal = `<XFC><CTR A="CTR1" B="customer"/>` +
	`<DVC A="DVC2" D="A00086000DF95501" F="00" G="FF000000006F6E"><DET A="DET2" B="1" C="1" E="x" F="0"/></DVC></XFC>`

func brokenAttrsFS() fstest.MapFS {
	return fstest.MapFS{
		"TASKDATA.XML": {Data: []byte(brokenAttrsTaskData)},
		"CTR00001.XML": {Data: []byte(brokenAttrsExternal)},
	}
}

func TestReadTaskDataSet_StrictFailsOnUnparsableAttributes(t *testing.T) {
	_, err := isoxml.ReadTaskDataSet(brokenAttrsFS())
	require.ErrorIs(t, err, isoxml.ErrParsingXML)
}

func TestReadTaskDataSet_RelaxedDropsUnparsableAttributes(t *testing.T) {
	var w isoxml.Warnings
	set, err := isoxml.ReadTaskDataSet(brokenAttrsFS(), isoxml.Relaxed(&w))
	require.NoError(t, err)

	dvc := set.TaskData.Device
	require.Len(t, dvc, 2)
	require.Len(t, dvc[0].DeviceProcessData, 1)
	dpd := dvc[0].DeviceProcessData[0]
	assert.Equal(t, "0001", dpd.DeviceProcessDataDDI, "the attributes that parse are kept")
	assert.Zero(t, dpd.DeviceProcessDataTriggerMethods)
	assert.Zero(t, dvc[0].DeviceValuePresentation[0].Scale)
	assert.Zero(t, dvc[1].DeviceElement[0].DeviceElementNumber)
	assert.Equal(t, uint16(1), dvc[1].DeviceElement[0].DeviceElementObjectId)
	assert.Equal(t, "customer", set.TaskData.Customer[0].CustomerDesignator)

	got := w.List()
	require.Len(t, got, 3)
	assert.Zero(t, w.Dropped())
	want := []struct{ file, element, attr, value string }{
		{"TASKDATA.XML", "DPD", "D", "abc"},
		{"TASKDATA.XML", "DVP", "C", "abc"},
		{"CTR00001.XML", "DET", "E", "x"},
	}
	for i, x := range want {
		assert.Equal(t, isoxml.WarningDroppedAttribute, got[i].Kind)
		assert.Equal(t, x.file, got[i].File)
		assert.Equal(t, x.element, got[i].Element)
		assert.Equal(t, x.attr, got[i].Attribute)
		assert.Equal(t, x.value, got[i].Value)
		assert.Positive(t, got[i].Line)
		require.Error(t, got[i].Err)
		assert.Contains(t, got[i].String(), x.file)
		assert.Contains(t, got[i].String(), x.element+" "+x.attr)
	}
	assert.Equal(t, 5, got[0].Line, "the line of the DPD")

	// A dropped attribute is written as if it were absent.
	out, err := isoxml.MarshalTaskData(set.TaskData)
	require.NoError(t, err)
	assert.Contains(t, string(out), `<DPD A="2" B="0001" C="1"`)
	assert.NotContains(t, string(out), "abc")
}

func TestReadTaskDataSet_RelaxedStillFailsOnBrokenXML(t *testing.T) {
	fsys := fstest.MapFS{"TASKDATA.XML": {Data: []byte(`<ISO11783_TaskData><DVC A="DVC1">`)}}
	var w isoxml.Warnings
	_, err := isoxml.ReadTaskDataSet(fsys, isoxml.Relaxed(&w))
	require.ErrorIs(t, err, isoxml.ErrParsingXML)
}

func TestReadTaskDataSet_RelaxedWithoutProblemsMatchesStrict(t *testing.T) {
	files := fixtureFiles(t, "deutz-fahr-external-files", keepName)
	strict, err := isoxml.ReadTaskDataSet(mapFSOf(files))
	require.NoError(t, err)
	var w isoxml.Warnings
	relaxed, err := isoxml.ReadTaskDataSet(mapFSOf(files), isoxml.Relaxed(&w))
	require.NoError(t, err)
	assert.Empty(t, w.List())
	a, err := isoxml.MarshalTaskData(strict.TaskData)
	require.NoError(t, err)
	b, err := isoxml.MarshalTaskData(relaxed.TaskData)
	require.NoError(t, err)
	assert.Equal(t, string(a), string(b))
}

func TestWarnings_AreCapped(t *testing.T) {
	var dpds strings.Builder
	for i := range 250 {
		fmt.Fprintf(&dpds, `<DPD A="%d" B="0001" C="1" D="x"/>`, i+1)
	}
	td := strings.Replace(brokenAttrsTaskData, `<DPD A="2" B="0001" C="1" D="abc"/>`, dpds.String(), 1)
	fsys := brokenAttrsFS()
	fsys["TASKDATA.XML"] = &fstest.MapFile{Data: []byte(td)}

	var w isoxml.Warnings
	_, err := isoxml.ReadTaskDataSet(fsys, isoxml.Relaxed(&w))
	require.NoError(t, err)
	assert.Len(t, w.List(), isoxml.DefaultMaxWarnings)
	assert.Equal(t, 252-isoxml.DefaultMaxWarnings, w.Dropped(), "250 DPDs, the DVP and the DET")
	assert.Equal(t, 252, w.Len())
	assert.Contains(t, w.String(), fmt.Sprintf("and %d more", 252-isoxml.DefaultMaxWarnings))

	w = isoxml.Warnings{Max: 2}
	_, err = isoxml.ReadTaskDataSet(fsys, isoxml.Relaxed(&w))
	require.NoError(t, err)
	assert.Len(t, w.List(), 2)
	assert.Equal(t, 250, w.Dropped())
}

func TestReadTaskDataSet_RelaxedNeedsWarnings(t *testing.T) {
	// A nil Warnings still relaxes; the warnings are only dropped.
	_, err := isoxml.ReadTaskDataSet(brokenAttrsFS(), isoxml.Relaxed(nil))
	require.NoError(t, err)
}

// Time log headers are read strictly, so opening one again neither warns
// again nor shares state between opens.
func TestReadTaskDataSet_RelaxedReadsTimeLogHeadersStrictly(t *testing.T) {
	fsys := brokenAttrsFS()
	fsys["TASKDATA.XML"] = &fstest.MapFile{Data: []byte(strings.Replace(brokenAttrsTaskData,
		`<XFR A="CTR00001" B="1"/>`, `<XFR A="CTR00001" B="1"/><TSK A="TSK1" G="4"><TLG A="TLG00001" C="1"/></TSK>`, 1))}
	fsys["TLG00001.XML"] = &fstest.MapFile{Data: []byte(`<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET1" D="zz"/></TIM>`)}
	fsys["TLG00001.BIN"] = &fstest.MapFile{}
	var w isoxml.Warnings
	set, err := isoxml.ReadTaskDataSet(fsys, isoxml.Relaxed(&w))
	require.NoError(t, err)
	before := w.Len()
	refs := set.BinaryFiles()
	require.Len(t, refs, 1)
	for range 2 {
		_, err := set.OpenTimeLog(&refs[0])
		require.ErrorIs(t, err, isoxml.ErrInvalidTimeLogHeader)
	}
	assert.Equal(t, before, w.Len())
}

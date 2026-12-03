package isoxml_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// TestVersion4Elements parses the elements that ISO 11783-10 version 4 added
// and that the model used to drop: AFE, BSN, CAT, GAN, GST and TCC, the root
// lang attribute and the ID attributes of PNT, PLN and LSG. XFC and the link
// list are covered by the TaskDataSet tests.
func TestVersion4Elements(t *testing.T) {
	td := parseFixture(t, "synthetic-version4-elements")

	assert.Equal(t, "en", td.LangAttr)

	require.Len(t, td.BaseStation, 1)
	assert.Equal(t, isoxml.BaseStation{
		BaseStationId:         "BSN1",
		BaseStationDesignator: "RTK base",
		BaseStationNorth:      52.123456789,
		BaseStationEast:       8.123456789,
		BaseStationUp:         61000,
	}, *td.BaseStation[0])

	require.Len(t, td.TaskControllerCapabilities, 1)
	tcc := td.TaskControllerCapabilities[0]
	assert.Equal(t, isoxml.TaskControllerCapabilities{
		TaskControllerControlFunctionNAME: "A00086000C20011A",
		TaskControllerDesignator:          "isoxml-go test TC",
		VersionNumber:                     isoxml.VersionMajorE2FDIS,
		ProvidedCapabilities:              31,
		NumberOfBoomsSectionControl:       1,
		NumberOfSectionsSectionControl:    16,
		NumberOfControlChannels:           16,
	}, *tcc)
	tcName, err := tcc.TaskControllerControlFunctionNAMEParsed()
	require.NoError(t, err)
	assert.Equal(t, tcc.TaskControllerControlFunctionNAME, tcName.EncodeHex())

	polygon := td.Partfield[0].Polygon[0]
	assert.Equal(t, "PLN1", polygon.PolygonId)
	assert.Equal(t, "LSG1", polygon.LineString[0].LinestringId)
	point := polygon.LineString[0].Points[0]
	assert.Equal(t, "PNT1", point.PointId)
	assert.InDelta(t, 0.02, float64(point.PointHorizontalAccuracy), 1e-12)
	assert.InDelta(t, 0.05, float64(point.PointVerticalAccuracy), 1e-12)

	out, err := isoxml.MarshalTaskData(td)
	require.NoError(t, err)
	reparsed, err := isoxml.UnmarshalTaskData(out)
	require.NoError(t, err)
	assert.Equal(t, td, reparsed)
}

// TestVersion4Elements_TaskChildren parses the CAT, GAN and GST elements of a
// Task.
func TestVersion4Elements_TaskChildren(t *testing.T) {
	task := parseFixture(t, "synthetic-version4-elements").Task[0]
	require.Len(t, task.ControlAssignment, 1)
	cat := task.ControlAssignment[0]
	assert.Equal(t, "A00086000C20011A", cat.SourceClientNAME)
	assert.Equal(t, "A00084000C200001", cat.UserClientNAME)
	assert.Equal(t, "FF000000406E65", cat.SourceDeviceStructureLabel)
	assert.Equal(t, "FF000000406E66", cat.UserDeviceStructureLabel)
	assert.Equal(t, uint16(0), cat.SourceDeviceElementNumber)
	assert.Equal(t, uint16(1), cat.UserDeviceElementNumber)
	assert.Equal(t, "0001", cat.ProcessDataDDI)
	require.NotNil(t, cat.AllocationStamp)
	assert.Equal(t, isoxml.AllocationStampTypeEffective, cat.AllocationStamp.Type)
	source, err := cat.SourceClientNAMEParsed()
	require.NoError(t, err)
	assert.Equal(t, cat.SourceClientNAME, source.EncodeHex())
	user, err := cat.UserClientNAMEParsed()
	require.NoError(t, err)
	assert.Equal(t, cat.UserClientNAME, user.EncodeHex())

	require.Len(t, task.GuidanceAllocation, 1)
	gan := task.GuidanceAllocation[0]
	assert.Equal(t, "GGP1", gan.GuidanceGroupIdRef)
	require.NotNil(t, gan.AllocationStamp)
	assert.Equal(t, "2026-05-04T09:30:00Z", gan.AllocationStamp.Stop)
	require.Len(t, gan.GuidanceShift, 1)
	gst := gan.GuidanceShift[0]
	assert.Equal(t, "GGP1", gst.GuidanceGroupIdRef)
	assert.Equal(t, "GPN1", gst.GuidancePatternIdRef)
	assert.Equal(t, int64(150), gst.GuidanceEastShift)
	assert.Equal(t, int64(-20), gst.GuidanceNorthShift)
	assert.Equal(t, int64(3000), gst.PropagationOffset)
	require.NotNil(t, gst.AllocationStamp)
	assert.Equal(t, "2026-05-04T08:45:00Z", gst.AllocationStamp.Start)
}

func TestAttachedFile(t *testing.T) {
	td := parseFixture(t, "cnh-intelliview-guidance")
	require.Len(t, td.AttachedFile, 1)
	assert.Equal(t, isoxml.AttachedFile{
		FilenameWithExtension: "LINKLIST.XML",
		Preserve:              isoxml.AttachedFilePreserveNo,
		ManufacturerGLN:       "SAE1939:094",
		FileType:              1,
	}, *td.AttachedFile[0])
}

func TestPointBinaryFileAttributes(t *testing.T) {
	td, err := isoxml.UnmarshalTaskData([]byte(`<ISO11783_TaskData VersionMajor="4" VersionMinor="3" DataTransferOrigin="1">` +
		`<PFD A="PFD1" C="F" D="1"><PNT A="2" C="" D="" J="PNT00001" K="1234"/></PFD></ISO11783_TaskData>`))
	require.NoError(t, err)
	point := td.Partfield[0].Point[0]
	assert.Equal(t, "PNT00001", point.Filename)
	assert.Equal(t, uint64(1234), point.Filelength)
}

func TestUnmarshalLinkList_RoundTrip(t *testing.T) {
	set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "synthetic-latin1"))
	require.NoError(t, err)
	out, err := isoxml.MarshalLinkList(set.LinkList)
	require.NoError(t, err)
	reparsed, err := isoxml.UnmarshalLinkList(out)
	require.NoError(t, err)
	assert.Equal(t, set.LinkList, reparsed)
	assert.Equal(t, "isoxml-go Testdaten", reparsed.ManagementSoftwareManufacturerAttr)
	assert.Equal(t, isoxml.DataTransferOriginFMIS, reparsed.DataTransferOriginAttr)

	_, err = isoxml.UnmarshalLinkList([]byte("<ISO11783_TaskData/>"))
	assert.ErrorIs(t, err, isoxml.ErrParsingXML)
}

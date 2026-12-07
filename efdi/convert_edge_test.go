package efdi_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/DKE-Data/isoxml-go/efdi"
)

const (
	syntheticEdgeZip      = "testdata/convert/synthetic-edge.efdi.zip"
	syntheticEdgeValidZip = "testdata/convert/synthetic-edge-valid.efdi.zip"
)

// TestSyntheticEdge_MatchesSource keeps the committed EFDI sets
// synthetic-edge.efdi.zip and synthetic-edge-valid.efdi.zip in step with
// syntheticEdgeSet and syntheticEdgeValidSet. Run `go test -run
// TestSyntheticEdge -update-convert-fixture` after changing the source,
// then rewrite the goldens with -update-goldens (testdata/convert/README.md).
func TestSyntheticEdge_MatchesSource(t *testing.T) {
	for file, want := range map[string]*efdi.TimeLogSet{
		syntheticEdgeZip:      syntheticEdgeSet(),
		syntheticEdgeValidZip: syntheticEdgeValidSet(),
	} {
		t.Run(filepath.Base(file), func(t *testing.T) {
			if *updateConvertFixture {
				var buf bytes.Buffer
				require.NoError(t, want.WriteZip(&buf))
				require.NoError(t, os.WriteFile(file, buf.Bytes(), 0o600))
			}
			got := readEFDI(t, file)
			assert.True(t, proto.Equal(want.DeviceDescription, got.DeviceDescription), "device description; run with -update-convert-fixture")
			require.Len(t, got.TimeLogs, len(want.TimeLogs))
			for i, f := range want.TimeLogs {
				assert.Equal(t, f.Name, got.TimeLogs[i].Name)
				assert.True(t, proto.Equal(f.TimeLog, got.TimeLogs[i].TimeLog), "%s; run with -update-convert-fixture", f.Name)
			}
		})
	}
}

// syntheticEdgeValidSet is syntheticEdgeSet without what ISO 11783-10
// cannot hold, so that WriteISOXML converts it: references to a value
// presentation and to missing objects, a missing parent, values beyond 32
// bits and the time log that refers to a device element the description
// lacks. It keeps process data that differ only in their DDI, a property
// referred to twice, two (device element, DDI) pairs with the same XOR, a
// value logged twice in a record, a position status that varies and is
// once reserved (9), an altitude, nanoseconds, text outside the BMP, a
// time log without records and one in a subdirectory.
func syntheticEdgeValidSet() *efdi.TimeLogSet {
	set := syntheticEdgeSet()
	dvc := set.DeviceDescription.GetDevice()[0]
	dvc.DeviceValuePresentation[1].Offset = 2_000_000_000
	dvc.DeviceProcessData[5].DeviceValuePresentationObjectId = 0
	dvc.DeviceProperty[0].DevicePropertyValue = -2_000_000_000
	root := dvc.DeviceElement[0]
	root.DeviceObjectReference = slices.DeleteFunc(root.DeviceObjectReference, func(r *efdi.DeviceObjectReference) bool {
		return r.GetDeviceObjectId() == 1 || r.GetDeviceObjectId() == 77
	})
	dvc.DeviceElement[2].ParentObjectId = 31
	first := set.TimeLogs[0].TimeLog.GetTime()[0]
	first.DataLogValue[4].ProcessDataValue = 2_000_000_000
	set.TimeLogs = slices.DeleteFunc(set.TimeLogs, func(f *efdi.TimeLogFile) bool { return f.Name == "TLG00004.bin" })
	return set
}

// syntheticEdgeSet is an invented EFDI time log set with the cases where
// IO-Tool's Java converter did something particular. WriteISOXML rejects
// it, for its first error (an offset beyond 32 bits); syntheticEdgeValidSet
// leaves out what cannot be written. It holds:
//   - process data that differ only in their DDI, referred to by one device
//     element, and a property referred to twice,
//   - references to a value presentation and to a missing object, a
//     missing parent and a reference to a missing value presentation,
//   - offsets, a property value and a logged value beyond 32 bits, and
//     designators and units outside the BMP,
//   - two (device element, DDI) pairs with the same XOR, a value logged
//     twice in a record, a position status that varies and is once
//     reserved (9), an altitude of 3,000,000 mm, and nanoseconds,
//   - a time log without records, one with a device element that the
//     description lacks, and one in a subdirectory.
func syntheticEdgeSet() *efdi.TimeLogSet {
	uid := func(n int64) *efdi.UID { return &efdi.UID{Number: n} }
	ref := func(oids ...uint32) []*efdi.DeviceObjectReference {
		var r []*efdi.DeviceObjectReference
		for _, o := range oids {
			r = append(r, &efdi.DeviceObjectReference{DeviceObjectId: o})
		}
		return r
	}
	label := func(s string) []byte { return []byte(s) }
	dd := &efdi.ISO11783_TaskData{
		VersionMajor:                   efdi.ISO11783_TaskData_VERSION_MAJOR_E2_DIS,
		VersionMinor:                   7,
		ManagementSoftwareManufacturer: "isoxml-go test data",
		TaskControllerManufacturer:     "Edge TC",
		DataTransferOrigin:             efdi.ISO11783_TaskData_DATA_TRANSFER_ORIGIN_MICS,
		Device: []*efdi.Device{
			{
				DeviceId:                uid(11),
				DeviceDesignator:        "Prüfgerät 🚜",
				DeviceSoftwareVersion:   "0.0.1",
				ClientName:              []byte{0xA0, 0x00, 0x86, 0x00, 0x0D, 0xF9, 0x55, 0x10},
				DeviceSerialNumber:      "EDGE-1",
				DeviceStructureLabel:    label("4000000"),
				DeviceLocalizationLabel: []byte{0xFF, 0x00, 0x00, 0x00, 0x40, 0x65, 0x64},
				DeviceValuePresentation: []*efdi.DeviceValuePresentation{
					{DeviceValuePresentationObjectId: 1, Offset: -5, Scale: 0.5, NumberOfDecimals: 1, UnitDesignator: "kg/ha"},
					{DeviceValuePresentationObjectId: 2, Offset: 5_000_000_000, Scale: 1e-3, NumberOfDecimals: 3, UnitDesignator: "µm 🚜"},
					{DeviceValuePresentationObjectId: 3, Scale: 1},
				},
				DeviceProcessData: []*efdi.DeviceProcessData{
					{
						DeviceProcessDataObjectId:       10,
						DeviceProcessDataDdi:            1,
						DeviceProcessDataProperty:       1,
						DeviceProcessDataTriggerMethods: 8,
						DeviceProcessDataDesignator:     "Rate",
						DeviceValuePresentationObjectId: 1,
					},
					{
						DeviceProcessDataObjectId:       11,
						DeviceProcessDataDdi:            2,
						DeviceProcessDataProperty:       1,
						DeviceProcessDataTriggerMethods: 8,
						DeviceProcessDataDesignator:     "Rate",
						DeviceValuePresentationObjectId: 1,
					},
					{DeviceProcessDataObjectId: 12, DeviceProcessDataDdi: 3, DeviceProcessDataTriggerMethods: 1},
					{DeviceProcessDataObjectId: 13, DeviceProcessDataDdi: 4, DeviceProcessDataTriggerMethods: 1},
					{
						DeviceProcessDataObjectId:       14,
						DeviceProcessDataDdi:            5,
						DeviceProcessDataProperty:       2,
						DeviceProcessDataTriggerMethods: 16,
						DeviceProcessDataDesignator:     "Ünïcode 🚜",
						DeviceValuePresentationObjectId: 2,
					},
					{
						DeviceProcessDataObjectId:       15,
						DeviceProcessDataDdi:            0xDFFE,
						DeviceProcessDataTriggerMethods: 1,
						DeviceProcessDataDesignator:     "PGN",
						DeviceValuePresentationObjectId: 99,
					},
				},
				DeviceProperty: []*efdi.DeviceProperty{
					{
						DevicePropertyObjectId:          20,
						DevicePropertyDdi:               0x86,
						DevicePropertyValue:             3_000_000_000,
						DevicePropertyDesignator:        "Offset",
						DeviceValuePresentationObjectId: 3,
					},
					{DevicePropertyObjectId: 21, DevicePropertyDdi: 0x87, DevicePropertyValue: -7},
				},
				DeviceElement: []*efdi.DeviceElement{
					{DeviceElementId: uid(101), DeviceElementObjectId: 30, DeviceElementType: efdi.DeviceElement_C_DEVICE, DeviceElementDesignator: "Root",
						DeviceObjectReference: ref(10, 11, 20, 1, 77, 20)},
					{
						DeviceElementId: uid(102), DeviceElementObjectId: 31, DeviceElementType: efdi.DeviceElement_C_FUNCTION,
						DeviceElementNumber: 1, ParentObjectId: 30,
						DeviceObjectReference: ref(12, 13, 14, 15, 21)},
					{
						DeviceElementId: uid(103), DeviceElementObjectId: 32, DeviceElementType: efdi.DeviceElement_C_SECTION,
						DeviceElementNumber: 2, ParentObjectId: 99,
						DeviceObjectReference: ref(12)},
				},
			},
			{
				DeviceId:                uid(12),
				ClientName:              []byte{0xA0, 0x00, 0x84, 0x00, 0x0D, 0xF9, 0x55, 0x11},
				DeviceStructureLabel:    label("5000000"),
				DeviceLocalizationLabel: []byte{0xFF, 0x00, 0x00, 0x00, 0x40, 0x65, 0x64},
				DeviceProcessData: []*efdi.DeviceProcessData{
					{DeviceProcessDataObjectId: 1, DeviceProcessDataDdi: 0x397, DeviceProcessDataTriggerMethods: 1},
				},
				DeviceElement: []*efdi.DeviceElement{
					{DeviceElementId: uid(201), DeviceElementObjectId: 2, DeviceElementType: efdi.DeviceElement_C_DEVICE, DeviceObjectReference: ref(1)},
				},
			},
		},
	}

	start := time.Date(2026, time.March, 29, 0, 59, 59, 999_999_999, time.UTC)
	at := func(d time.Duration) *timestamppb.Timestamp { return timestamppb.New(start.Add(d)) }
	dlv := func(det int64, ddi uint32, v int64) *efdi.DataLogValue {
		return &efdi.DataLogValue{DeviceElementIdRef: uid(det), ProcessDataDdi: ddi, ProcessDataValue: v}
	}
	pos := func(north, east float64, up int64, status efdi.Position_PositionStatus) *efdi.Position {
		return &efdi.Position{PositionNorth: north, PositionEast: east, PositionUp: up, PositionStatus: status}
	}
	return &efdi.TimeLogSet{
		DeviceDescription: dd,
		TimeLogs: []*efdi.TimeLogFile{
			{Name: "TLG00001.bin", TimeLog: &efdi.TimeLog{Filename: "TLG00001", Time: []*efdi.Time{
				{Start: at(0), PositionStart: pos(52.123456789, -7.000000051, 0, efdi.Position_D_RTK_FINTEGER), DataLogValue: []*efdi.DataLogValue{
					dlv(101, 1, 100), dlv(101, 1, 200), dlv(102, 3, -1), dlv(103, 2, 42), dlv(201, 0x397, 5_000_000_000),
				}},
				{Start: at(1500 * time.Millisecond), PositionStart: pos(52.1234568, -7.0000001, 0, efdi.Position_PositionStatus(9)),
					DataLogValue: []*efdi.DataLogValue{
						dlv(102, 5, 7), dlv(102, 0xDFFE, 0x12345678),
					}},
				{Start: at(2 * time.Second), PositionStart: pos(-0.00000009, 179.99999999, 0, efdi.Position_D_ERROR)},
			}}},
			{Name: "TLG00003.bin", TimeLog: &efdi.TimeLog{Filename: "TLG00003"}},
			{Name: "TLG00004.bin", TimeLog: &efdi.TimeLog{Filename: "TLG00004", Time: []*efdi.Time{
				{Start: at(time.Hour), PositionStart: pos(50, 8, 0, efdi.Position_D_GNSS), DataLogValue: []*efdi.DataLogValue{dlv(101, 1, 1)}},
				{
					Start:         at(time.Hour + time.Second),
					PositionStart: pos(50, 8, 0, efdi.Position_D_GNSS),
					DataLogValue:  []*efdi.DataLogValue{dlv(999, 1, 1)},
				},
			}}},
			{Name: "sub/TLG00007.bin", TimeLog: &efdi.TimeLog{Filename: "TLG00007", Time: []*efdi.Time{
				{
					Start:         at(48 * time.Hour),
					PositionStart: pos(-33.5, 151.25, 3_000_000, efdi.Position_D_NOT_AVAILABLE),
					DataLogValue:  []*efdi.DataLogValue{dlv(102, 3, -5)},
				},
				{Start: at(48*time.Hour + 10*time.Millisecond), PositionStart: pos(-33.5000001, 151.2500001, -12, efdi.Position_D_DGNSS)},
			}}},
		},
	}
}

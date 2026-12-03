package efdi_test

import (
	"archive/zip"
	"bytes"
	"flag"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/DKE-Data/isoxml-go/efdi"
)

var update = flag.Bool("update", false, "rewrite the synthetic payload zip from syntheticEntries")

const (
	syntheticZip      = "synthetic-timelog.zip"
	syntheticTimeLog  = "TLG00001.bin"
	syntheticYieldDDI = 0x0054
)

// TestSyntheticZip_MatchesSource keeps the committed synthetic zip in step
// with the Go source below. Run `go test -run TestSyntheticZip -update` after
// changing the source, then regenerate the Java JSON as testdata/README.md
// describes.
func TestSyntheticZip_MatchesSource(t *testing.T) {
	path := filepath.Join(syntheticDir, syntheticZip)
	want := syntheticEntries()
	if *update {
		writeZip(t, path, want)
	}

	got := readZip(t, path)

	require.Len(t, got, len(want))
	for name, msg := range want {
		decoded := newMessage(name)
		require.NoError(t, proto.Unmarshal(got[name], decoded), name)
		assert.True(t, proto.Equal(msg, decoded), "%s differs from syntheticEntries; run with -update", name)
	}
}

// syntheticEntries is an EFDI Timelog with invented data. It covers the JSON
// cases where Java and Go print differently or where defaults matter: zero
// and unset fields, 64-bit integers, negative sint64, bytes, integral and
// small doubles, NaN and infinity, timestamps with nanoseconds, enums and
// non-ASCII text.
func syntheticEntries() map[string]proto.Message {
	return map[string]proto.Message{
		deviceDescriptionName: syntheticTaskData(),
		syntheticTimeLog:      syntheticTimeLogMessage(),
	}
}

func uid(number int64, uri ...string) *efdi.UID {
	return &efdi.UID{Number: number, Uri: uri}
}

func syntheticTaskData() *efdi.ISO11783_TaskData {
	boundary := &efdi.LineString{
		LineStringType: efdi.LineString_A_POLYGON_EXTERIOR,
		Point: []*efdi.Point{
			{PointType: efdi.Point_A_OTHER, PointNorth: 52.0, PointEast: 8.0},
			{PointType: efdi.Point_A_OTHER, PointNorth: 52.001, PointEast: 8.0, PointUp: -12},
			{PointType: efdi.Point_A_OTHER, PointNorth: 52.001, PointEast: 8.0015, PointHorizontalAccuracy: 1e-05},
		},
	}
	return &efdi.ISO11783_TaskData{
		VersionMajor:                   efdi.ISO11783_TaskData_VERSION_MAJOR_E2_FDIS,
		VersionMinor:                   3,
		ManagementSoftwareManufacturer: "isoxml-go test data",
		DataTransferOrigin:             efdi.ISO11783_TaskData_DATA_TRANSFER_ORIGIN_FMIS,
		DataTransferLanguage:           "de",
		Customer: []*efdi.Customer{{
			CustomerId:       uid(1, "CTR"),
			CustomerLastName: "Testkunde Ä",
			CustomerEmail:    "customer@example.com",
		}},
		Farm: []*efdi.Farm{{
			FarmId:         uid(1, "FRM"),
			FarmDesignator: "Synthetic farm",
			CustomerIdRef:  uid(1, "CTR"),
		}},
		Partfield: []*efdi.Partfield{{
			PartfieldId:         uid(1, "PFD"),
			PartfieldDesignator: "Field 1",
			PartfieldArea:       math.MaxUint64,
			CustomerIdRef:       uid(1, "CTR"),
			FarmIdRef:           uid(1, "FRM"),
			Polygon: []*efdi.Polygon{{
				PolygonType: efdi.Polygon_A_PARTFIELD_BOUNDARY,
				PolygonArea: 12345,
				LineString:  []*efdi.LineString{boundary},
			}},
		}},
		Device: []*efdi.Device{syntheticDevice()},
	}
}

func syntheticDevice() *efdi.Device {
	return &efdi.Device{
		DeviceId:                uid(math.MinInt64, "DVC"),
		DeviceDesignator:        "Synthetic sprayer",
		ClientName:              []byte{0xa0, 0x00, 0x84, 0x00, 0x0d, 0x75, 0x50, 0xd6},
		DeviceStructureLabel:    []byte("1234567"),
		DeviceLocalizationLabel: []byte{0xff, 0x00, 0x00, 0x00, 0x00, 0x6e, 0x65},
		DeviceElement: []*efdi.DeviceElement{
			{
				DeviceElementId:         uid(1, "DET"),
				DeviceElementObjectId:   1,
				DeviceElementType:       efdi.DeviceElement_C_DEVICE,
				DeviceElementDesignator: "Sprayer",
				DeviceObjectReference:   []*efdi.DeviceObjectReference{{DeviceObjectId: 10}},
			},
			{
				DeviceElementId:       uid(2, "DET"),
				DeviceElementObjectId: 2,
				DeviceElementType:     efdi.DeviceElement_C_SECTION,
				DeviceElementNumber:   1,
				ParentObjectId:        1,
			},
		},
		DeviceProcessData: []*efdi.DeviceProcessData{{
			DeviceProcessDataObjectId:       10,
			DeviceProcessDataDdi:            syntheticYieldDDI,
			DeviceProcessDataProperty:       1,
			DeviceProcessDataTriggerMethods: 31,
			DeviceProcessDataDesignator:     "Yield",
			DeviceValuePresentationObjectId: 20,
		}},
		DeviceValuePresentation: []*efdi.DeviceValuePresentation{
			{DeviceValuePresentationObjectId: 20, Offset: -5, Scale: 12.0, NumberOfDecimals: 1, UnitDesignator: "t/ha"},
			{DeviceValuePresentationObjectId: 21, Scale: 0.001},
		},
	}
}

func syntheticTimeLogMessage() *efdi.TimeLog {
	start := time.Date(2026, 5, 4, 10, 0, 0, 123456789, time.UTC)
	return &efdi.TimeLog{
		Filename:    "TLG00001",
		Filelength:  4096,
		TimeLogType: efdi.TimeLog_C_BINARY_TIMELOG,
		Time: []*efdi.Time{
			{
				Start: timestamppb.New(start),
				Type:  efdi.Time_D_EFFECTIVE,
				PositionStart: &efdi.Position{
					PositionNorth:      52.0005,
					PositionEast:       8.0005,
					PositionUp:         -3,
					PositionStatus:     efdi.Position_D_RTK_FINTEGER,
					Pdop:               1.5,
					Hdop:               math.NaN(),
					NumberOfSatellites: 14,
					GpsUtcTimestamp:    timestamppb.New(start),
				},
				DataLogValue: []*efdi.DataLogValue{
					{ProcessDataDdi: syntheticYieldDDI, ProcessDataValue: 42000, DeviceElementIdRef: uid(2, "DET")},
					{ProcessDataDdi: syntheticYieldDDI, ProcessDataValue: -1, DeviceElementIdRef: uid(1, "DET")},
				},
			},
			{
				Start:    timestamppb.New(start.Add(time.Second)),
				Stop:     timestamppb.New(start.Add(2 * time.Second)),
				Duration: 1,
				Type:     efdi.Time_D_EFFECTIVE,
				PositionStart: &efdi.Position{
					PositionNorth: 52.0006,
					PositionEast:  8.0,
					Pdop:          math.Inf(1),
				},
				DataLogValue: []*efdi.DataLogValue{
					{ProcessDataDdi: syntheticYieldDDI, ProcessDataValue: 0, DeviceElementIdRef: uid(2, "DET")},
				},
			},
			{Type: efdi.Time_D_NOTSET},
		},
	}
}

func writeZip(t *testing.T, path string, entries map[string]proto.Message) {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	modified := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, name := range []string{deviceDescriptionName, syntheticTimeLog} {
		data, err := proto.MarshalOptions{Deterministic: true}.Marshal(entries[name])
		require.NoError(t, err)
		f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified})
		require.NoError(t, err)
		_, err = f.Write(data)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o600))
}

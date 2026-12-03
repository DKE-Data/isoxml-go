package efdi_test

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/DKE-Data/isoxml-go/efdi"
	"github.com/DKE-Data/isoxml-go/isoxml"
)

const unitTaskData = `<ISO11783_TaskData VersionMajor="4" VersionMinor="3"
    ManagementSoftwareManufacturer="m" ManagementSoftwareVersion="1" DataTransferOrigin="1">
  <DVC A="DVC1" B="Used" D="A00086000DF95501" F="31" G="FF000000406564">
    <DET A="DET1" B="1" C="1" E="0" F="0"/>
  </DVC>
  <DVC A="DVC2" B="Unused" D="A00086000DF95502" F="32" G="FF000000406564">
    <DET A="DET2" B="1" C="1" E="0" F="0"/>
  </DVC>
  <TSK A="TSK1" G="4">%s</TSK>
</ISO11783_TaskData>`

// unitSet returns a set with one time log per header; every record logs
// the value 7 in the first column.
func unitSet(t *testing.T, headers ...string) *isoxml.TaskDataSet {
	t.Helper()
	set, err := isoxml.ReadTaskDataSet(unitFS(t, headers...))
	require.NoError(t, err)
	return set
}

func unitFS(t *testing.T, headers ...string) fstest.MapFS {
	t.Helper()
	fsys := fstest.MapFS{}
	tlgs := ""
	for i, h := range headers {
		name := "TLG0000" + string(rune('1'+i))
		tlgs += `<TLG A="` + name + `" C="1"/>`
		header, err := isoxml.ParseTimeLogHeader(bytes.NewReader([]byte(h)))
		require.NoError(t, err)
		var bin bytes.Buffer
		enc := isoxml.NewTimeLogEncoder(header, &bin)
		for s := range 3 {
			tt, err := isoxml.TimeLogTimeOf(time.Date(2026, 6, 1, 12, 0, s, 0, time.UTC))
			require.NoError(t, err)
			rec := &isoxml.TimeLogRecord{HasTime: true, Time: tt, Position: isoxml.TimeLogPosition{
				Fields: header.Logged, North: 50, East: 8, Status: 4, PDOP: 1.5, Satellites: 12,
				GPSUTCTime: 43_200_000 + uint32(s)*1000, GPSUTCDate: 16954,
			}}
			if len(header.DataLogValues) > 0 {
				rec.Values = []isoxml.TimeLogValue{{Index: 0, DDI: header.DDIs[0], Raw: 7}}
			}
			require.NoError(t, enc.Encode(rec))
		}
		require.NoError(t, enc.Flush())
		fsys[name+".XML"] = &fstest.MapFile{Data: []byte(h)}
		fsys[name+".BIN"] = &fstest.MapFile{Data: bin.Bytes()}
	}
	fsys["TASKDATA.XML"] = &fstest.MapFile{Data: []byte(unitTaskDataWith(tlgs))}
	return fsys
}

// unitTaskDataWith returns unitTaskData with the given TLG elements.
func unitTaskDataWith(tlgs string) string {
	return strings.Replace(unitTaskData, "%s", tlgs, 1)
}

func TestFromTaskDataSet_RequiresTimeZone(t *testing.T) {
	_, err := efdi.FromTaskDataSet(unitSet(t), nil)
	require.ErrorIs(t, err, isoxml.ErrNoTimezone)
}

func TestFromTaskDataSet_WithoutTimeLogsDescribesAllDevices(t *testing.T) {
	got, err := efdi.FromTaskDataSet(unitSet(t), time.UTC)
	require.NoError(t, err)
	assert.Empty(t, got.TimeLogs)
	assert.Len(t, got.DeviceDescription.GetDevice(), 2)
	assert.Equal(t, uint32(3), got.DeviceDescription.GetVersionMinor())
}

func TestFromTaskDataSet_OneTimeLogDescribesItsDevices(t *testing.T) {
	got, err := efdi.FromTaskDataSet(unitSet(t, `<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET1"/></TIM>`), time.UTC)
	require.NoError(t, err)
	require.Len(t, got.DeviceDescription.GetDevice(), 1)
	assert.Equal(t, "Used", got.DeviceDescription.GetDevice()[0].GetDeviceDesignator())
	require.Len(t, got.TimeLogs, 1)
	assert.Len(t, got.TimeLogs[0].TimeLog.GetTime(), 3)
}

// IO-Tool's reader reads a fixed position status, PDOP or number of
// satellites with the wrong type and ends the time log before its first
// record; Go converts them. The GPS UTC time and date convert in both.
func TestFromTaskDataSet_ConvertsFixedPositionValues(t *testing.T) {
	set := unitSet(t, `<TIM A="" D="4"><PTN A="" B="" D="3" E="2.5" G="9" H="" I=""/><DLV A="0001" B="" C="DET1"/></TIM>`)
	got, err := efdi.FromTaskDataSet(set, time.UTC)
	require.NoError(t, err)
	times := got.TimeLogs[0].TimeLog.GetTime()
	require.Len(t, times, 3)
	p := times[1].GetPositionStart()
	assert.Equal(t, efdi.Position_D_PRECISE_GNSS, p.GetPositionStatus())
	assert.InDelta(t, 2.5, p.GetPdop(), 1e-6)
	assert.Equal(t, uint32(9), p.GetNumberOfSatellites())
	// 16954 days after 1980-01-01 and 43,201,000 ms.
	assert.Equal(t, time.Date(1980, 1, 1+16954, 12, 0, 1, 0, time.UTC), p.GetGpsUtcTimestamp().AsTime())
}

func TestFromTaskDataSet_MissingDeviceElement(t *testing.T) {
	const missing = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET9"/></TIM>`
	const fine = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET1"/></TIM>`

	_, err := efdi.FromTaskDataSet(unitSet(t, missing), time.UTC)
	require.ErrorIs(t, err, efdi.ErrInvalidReference, "the device description of a single time log needs every DLV")

	got, err := efdi.FromTaskDataSet(unitSet(t, missing, fine), time.UTC)
	require.NoError(t, err)
	assert.Empty(t, got.TimeLogs[0].TimeLog.GetTime(), "Java ends the time log before its first record with a value")
	assert.Len(t, got.TimeLogs[1].TimeLog.GetTime(), 3)
}

func TestFromTaskDataSet_FailsLikeJava(t *testing.T) {
	t.Run("empty binary file", func(t *testing.T) {
		fsys := fstest.MapFS{
			"TASKDATA.XML": {Data: []byte(unitTaskDataWith(`<TLG A="TLG00001" C="1"/>`))},
			"TLG00001.XML": {Data: []byte(`<TIM A="" D="4"><PTN A="" B=""/></TIM>`)},
			"TLG00001.BIN": {Data: nil},
		}
		set, err := isoxml.ReadTaskDataSet(fsys)
		require.NoError(t, err)
		_, err = efdi.FromTaskDataSet(set, time.UTC)
		require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
	})
	t.Run("unparsable header", func(t *testing.T) {
		fsys := fstest.MapFS{
			"TASKDATA.XML": {Data: []byte(unitTaskDataWith(`<TLG A="TLG00001" C="1"/>`))},
			"TLG00001.XML": {Data: []byte(`<TIM A="" D="4"><PTN A="" B=""`)},
			"TLG00001.BIN": {Data: []byte{1, 2, 3}},
		}
		set, err := isoxml.ReadTaskDataSet(fsys)
		require.NoError(t, err)
		_, err = efdi.FromTaskDataSet(set, time.UTC)
		require.ErrorIs(t, err, isoxml.ErrInvalidTimeLogHeader)
	})
	t.Run("missing files are left out", func(t *testing.T) {
		fsys := fstest.MapFS{
			"TASKDATA.XML": {Data: []byte(unitTaskDataWith(`<TLG A="TLG00001" C="1"/>`))},
		}
		set, err := isoxml.ReadTaskDataSet(fsys)
		require.NoError(t, err)
		got, err := efdi.FromTaskDataSet(set, time.UTC)
		require.NoError(t, err)
		assert.Empty(t, got.TimeLogs)
	})
}

func zipOf(t *testing.T, entries map[string][]byte, order ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range order {
		f, err := w.Create(name)
		require.NoError(t, err)
		_, err = f.Write(entries[name])
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

func marshal(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	require.NoError(t, err)
	return b
}

func TestReadTimeLogSetZip(t *testing.T) {
	tl := &efdi.TimeLog{Filename: "TLG00001", Time: []*efdi.Time{{Start: timestamppb.New(time.Unix(1_700_000_000, 0))}}}
	data := zipOf(t, map[string][]byte{
		"x/devicedescription.BIN": marshal(t, &efdi.ISO11783_TaskData{ManagementSoftwareManufacturer: "m"}),
		"x/TLG00001.bin":          marshal(t, tl),
		"TLG00002.BIN":            {0xFF},
		"notes.txt":               []byte("ignored"),
		"dir/":                    nil,
	}, "x/devicedescription.BIN", "x/TLG00001.bin", "TLG00002.BIN", "notes.txt", "dir/")

	set, err := efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	assert.Equal(t, "m", set.DeviceDescription.GetManagementSoftwareManufacturer())
	require.Len(t, set.TimeLogs, 1, "only entries ending in .bin are time logs, as in Java")
	assert.Equal(t, "x/TLG00001.bin", set.TimeLogs[0].Name)
	assert.True(t, proto.Equal(tl, set.TimeLogs[0].TimeLog))

	_, err = efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)), efdi.WithMaxBytes(10))
	require.ErrorIs(t, err, efdi.ErrSetTooLarge)

	bad := zipOf(t, map[string][]byte{"TLG00001.bin": {0xFF}}, "TLG00001.bin")
	_, err = efdi.ReadTimeLogSetZip(bytes.NewReader(bad), int64(len(bad)))
	require.Error(t, err)

	_, err = efdi.ReadTimeLogSetZip(bytes.NewReader([]byte("no zip")), 6)
	require.Error(t, err)
}

// isoxml-go's protos have the package efdi, IO-Tool's dke.data.common.proto,
// so the type URL of an Any packing an EFDI message differs. The library
// never packs one itself; an Any it reads keeps its type URL.
func TestAnyTypeURLsPassThrough(t *testing.T) {
	javaAny := &anypb.Any{TypeUrl: "type.googleapis.com/dke.data.common.proto.UID", Value: marshal(t, &efdi.UID{Number: 5})}
	set := &efdi.TimeLogSet{
		DeviceDescription: &efdi.ISO11783_TaskData{Extension: []*anypb.Any{javaAny}},
		TimeLogs: []*efdi.TimeLogFile{{Name: "TLG00001.bin", TimeLog: &efdi.TimeLog{
			Filename: "TLG00001", Extension: []*anypb.Any{javaAny},
			Time: []*efdi.Time{{Start: timestamppb.New(time.Unix(1_700_000_000, 0)), Extension: []*anypb.Any{javaAny}}},
		}}},
	}
	read := roundTrip(t, set)
	assert.True(t, proto.Equal(set.DeviceDescription, read.DeviceDescription))
	assert.True(t, proto.Equal(set.TimeLogs[0].TimeLog, read.TimeLogs[0].TimeLog))

	at := time.Unix(1_800_000_000, 0)
	moved, err := read.Export(efdi.ExportOptions{ReplaceTime: &at})
	require.NoError(t, err)
	assert.Equal(t, javaAny.GetTypeUrl(), moved.TimeLogs[0].TimeLog.GetTime()[0].GetExtension()[0].GetTypeUrl())
	assert.Equal(t, javaAny.GetTypeUrl(), moved.DeviceDescription.GetExtension()[0].GetTypeUrl())
}

func TestExport_Errors(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	_, err := (&efdi.TimeLogSet{}).Export(efdi.ExportOptions{ReplaceTime: &at})
	require.ErrorIs(t, err, efdi.ErrNoDeviceDescription)

	dd := &efdi.ISO11783_TaskData{}
	_, err = (&efdi.TimeLogSet{DeviceDescription: dd}).Export(efdi.ExportOptions{ReplaceTime: &at})
	require.ErrorIs(t, err, efdi.ErrNoTimeLog)

	_, err = (&efdi.TimeLogSet{DeviceDescription: dd}).Export(efdi.ExportOptions{TimeLog: "TLG00009.bin"})
	require.ErrorIs(t, err, efdi.ErrTimeLogNotFound)

	unchanged := &efdi.TimeLogSet{}
	got, err := unchanged.Export(efdi.ExportOptions{Skip: 5})
	require.NoError(t, err)
	assert.Same(t, unchanged, got, "without TimeLog and ReplaceTime the set is exported unchanged")
}

func TestExport_NegativeSkipCountsAsZero(t *testing.T) {
	set := syntheticEdgeSet()
	at := time.Unix(1_800_000_000, 0)
	got, err := set.Export(efdi.ExportOptions{TimeLog: "TLG00001.bin", Skip: -3, ReplaceTime: &at})
	require.NoError(t, err)
	require.Len(t, got.TimeLogs, 1)
	assert.Len(t, got.TimeLogs[0].TimeLog.GetTime(), 3)
	assert.True(t, at.Equal(got.TimeLogs[0].TimeLog.GetTime()[0].GetStart().AsTime()))
}

func TestWriteISOXML_RejectsWhatJavaCannotWrite(t *testing.T) {
	valid := func() *efdi.Device {
		return &efdi.Device{
			DeviceId: &efdi.UID{Number: 1}, ClientName: make([]byte, 8), DeviceLocalizationLabel: make([]byte, 7),
			DeviceValuePresentation: []*efdi.DeviceValuePresentation{{DeviceValuePresentationObjectId: 1, Scale: 1}},
			DeviceProcessData:       []*efdi.DeviceProcessData{{DeviceProcessDataObjectId: 2, DeviceProcessDataDdi: 1}},
			DeviceElement:           []*efdi.DeviceElement{{DeviceElementObjectId: 3, DeviceElementType: efdi.DeviceElement_C_DEVICE}},
		}
	}
	cases := map[string]func(d *efdi.Device){
		"client NAME":        func(d *efdi.Device) { d.ClientName = make([]byte, 9) },
		"structure label":    func(d *efdi.Device) { d.DeviceStructureLabel = make([]byte, 40) },
		"localization label": func(d *efdi.Device) { d.DeviceLocalizationLabel = make([]byte, 6) },
		"scale":              func(d *efdi.Device) { d.DeviceValuePresentation[0].Scale = 1 / zero() },
		"decimals":           func(d *efdi.Device) { d.DeviceValuePresentation[0].NumberOfDecimals = 8 },
		"DDI":                func(d *efdi.Device) { d.DeviceProcessData[0].DeviceProcessDataDdi = 0x10000 },
		"property":           func(d *efdi.Device) { d.DeviceProcessData[0].DeviceProcessDataProperty = 6 },
		"trigger methods":    func(d *efdi.Device) { d.DeviceProcessData[0].DeviceProcessDataTriggerMethods = 32 },
		"presentation kind": func(d *efdi.Device) {
			d.DeviceProcessData = append(d.DeviceProcessData,
				&efdi.DeviceProcessData{DeviceProcessDataObjectId: 5, DeviceValuePresentationObjectId: 2})
		},
		"element type":   func(d *efdi.Device) { d.DeviceElement[0].DeviceElementType = 0 },
		"element number": func(d *efdi.Device) { d.DeviceElement[0].DeviceElementNumber = 4096 },
		"parent kind":    func(d *efdi.Device) { d.DeviceElement[0].ParentObjectId = 2 },
		"property DDI":   func(d *efdi.Device) { d.DeviceProperty = []*efdi.DeviceProperty{{DevicePropertyDdi: 0x10000}} },
		"property presentation": func(d *efdi.Device) {
			d.DeviceProperty = []*efdi.DeviceProperty{{DevicePropertyObjectId: 4, DeviceValuePresentationObjectId: 2}}
		},
	}
	set := &efdi.TimeLogSet{DeviceDescription: &efdi.ISO11783_TaskData{Device: []*efdi.Device{valid()}}}
	require.NoError(t, set.WriteISOXMLZip(&bytes.Buffer{}))
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			d := valid()
			breakIt(d)
			set := &efdi.TimeLogSet{DeviceDescription: &efdi.ISO11783_TaskData{Device: []*efdi.Device{d}}}
			require.ErrorIs(t, set.WriteISOXMLZip(&bytes.Buffer{}), efdi.ErrInvalidDeviceDescription)
		})
	}

	require.ErrorIs(t, (&efdi.TimeLogSet{}).WriteISOXMLZip(&bytes.Buffer{}), efdi.ErrNoDeviceDescription)

	t.Run("too many columns", func(t *testing.T) {
		d := valid()
		d.DeviceElement[0].DeviceElementId = &efdi.UID{Number: 1}
		tim := &efdi.Time{Start: timestamppb.New(time.Unix(1_700_000_000, 0))}
		for ddi := range uint32(256) {
			tim.DataLogValue = append(tim.DataLogValue, &efdi.DataLogValue{DeviceElementIdRef: &efdi.UID{Number: 1}, ProcessDataDdi: 0x1000 + ddi})
		}
		set := &efdi.TimeLogSet{
			DeviceDescription: &efdi.ISO11783_TaskData{Device: []*efdi.Device{d}},
			TimeLogs:          []*efdi.TimeLogFile{{Name: "TLG00001.bin", TimeLog: &efdi.TimeLog{Time: []*efdi.Time{tim}}}},
		}
		require.ErrorIs(t, set.WriteISOXMLZip(&bytes.Buffer{}), efdi.ErrInvalidTimeLog)
	})
}

func zero() float64 { return 0 }

func TestFromTaskDataSet_ParameterGroupNeedsItsAttributes(t *testing.T) {
	const withoutBits = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="DFFE" B="" C="DET1" D="61184"/></TIM>`
	got, err := efdi.FromTaskDataSet(unitSet(t, withoutBits), time.UTC)
	require.NoError(t, err)
	assert.Empty(t, got.TimeLogs[0].TimeLog.GetTime(), "Java cannot parse the missing start and stop bits")

	const complete = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="DFFE" B="" C="DET1" D="61184" E="0" F="7"/></TIM>`
	got, err = efdi.FromTaskDataSet(unitSet(t, complete), time.UTC)
	require.NoError(t, err)
	times := got.TimeLogs[0].TimeLog.GetTime()
	require.Len(t, times, 3)
	v := times[0].GetDataLogValue()[0]
	assert.Equal(t, uint64(61184), v.GetDataLogPgn())
	assert.Equal(t, uint32(0), v.GetDataLogPgnStartBit())
	assert.Equal(t, uint32(7), v.GetDataLogPgnStopBit())
}

// Java reads the GPS UTC time and date only when the header has both, so
// a last record cut off inside the time alone still converts.
func TestFromTaskDataSet_TruncatedRecord(t *testing.T) {
	convert := func(header string, cut int) int {
		fsys := unitFS(t, header)
		bin := fsys["TLG00001.BIN"].Data
		fsys["TLG00001.BIN"] = &fstest.MapFile{Data: bin[:len(bin)-cut]}
		set, err := isoxml.ReadTaskDataSet(fsys)
		require.NoError(t, err)
		got, err := efdi.FromTaskDataSet(set, time.UTC)
		require.NoError(t, err)
		return len(got.TimeLogs[0].TimeLog.GetTime())
	}
	// Each record: time, north, east, H (4 bytes), value count, no values.
	assert.Equal(t, 3, convert(`<TIM A="" D="4"><PTN A="" B="" H=""/></TIM>`, 3))
	assert.Equal(t, 2, convert(`<TIM A="" D="4"><PTN A="" B="" H="" I=""/></TIM>`, 3))
	assert.Equal(t, 2, convert(`<TIM A="" D="4"><PTN A="" B=""/></TIM>`, 6))
}

func TestDuplicateTimeLogs(t *testing.T) {
	fsys := unitFS(t, `<TIM A="" D="4"><PTN A="" B=""/></TIM>`)
	fsys["TASKDATA.XML"] = &fstest.MapFile{Data: []byte(unitTaskDataWith(`<TLG A="TLG00001" C="1"/><TLG A="TLG00001" C="1"/>`))}
	set, err := isoxml.ReadTaskDataSet(fsys)
	require.NoError(t, err)
	_, err = efdi.FromTaskDataSet(set, time.UTC)
	require.ErrorIs(t, err, efdi.ErrDuplicateTimeLog)

	twice := &efdi.TimeLogSet{TimeLogs: []*efdi.TimeLogFile{
		{Name: "a.bin", TimeLog: &efdi.TimeLog{}},
		{Name: "a.bin", TimeLog: &efdi.TimeLog{}},
	}}
	require.ErrorIs(t, twice.WriteZip(&bytes.Buffer{}), efdi.ErrDuplicateTimeLog)
}

// Export checks the times as protobuf-java-util's Timestamps.between and
// add do.
func TestExport_InvalidTimes(t *testing.T) {
	at := time.Unix(1_800_000_000, 0)
	set := func(start *timestamppb.Timestamp) *efdi.TimeLogSet {
		return &efdi.TimeLogSet{
			DeviceDescription: &efdi.ISO11783_TaskData{},
			TimeLogs: []*efdi.TimeLogFile{{
				Name: "TLG00001.bin", TimeLog: &efdi.TimeLog{Filename: "TLG00001", Time: []*efdi.Time{{Start: start}}},
			}},
		}
	}
	_, err := set(&timestamppb.Timestamp{Seconds: 1, Nanos: -5}).Export(efdi.ExportOptions{ReplaceTime: &at})
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)

	yearZero := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err = set(timestamppb.New(at)).Export(efdi.ExportOptions{ReplaceTime: &yearZero})
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)

	got, err := set(nil).Export(efdi.ExportOptions{ReplaceTime: &at})
	require.NoError(t, err, "a missing start counts as the epoch, as in protobuf-java")
	assert.True(t, at.Equal(got.TimeLogs[0].TimeLog.GetTime()[0].GetStart().AsTime()))
}

func TestWriteISOXML_TimeLogLimits(t *testing.T) {
	device := &efdi.Device{
		DeviceId: &efdi.UID{Number: 1}, ClientName: make([]byte, 8), DeviceLocalizationLabel: make([]byte, 7),
		DeviceElement: []*efdi.DeviceElement{{DeviceElementId: &efdi.UID{Number: 1}, DeviceElementType: efdi.DeviceElement_C_DEVICE}},
	}
	write := func(times ...*efdi.Time) (map[string][]byte, error) {
		set := &efdi.TimeLogSet{
			DeviceDescription: &efdi.ISO11783_TaskData{Device: []*efdi.Device{device}},
			TimeLogs:          []*efdi.TimeLogFile{{Name: "TLG00001.bin", TimeLog: &efdi.TimeLog{Time: times}}},
		}
		var buf bytes.Buffer
		if err := set.WriteISOXMLZip(&buf); err != nil {
			return nil, err
		}
		return zipFiles(t, buf.Bytes()), nil
	}
	ok := &efdi.Time{Start: timestamppb.New(time.Unix(1_700_000_000, 0)), PositionStart: &efdi.Position{PositionNorth: 50}}

	_, err := write(ok, &efdi.Time{Start: &timestamppb.Timestamp{Seconds: 1e17}})
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog, "Java ends the binary file before a time outside Instant's range")

	_, err = write(&efdi.Time{Start: ok.GetStart(), PositionStart: &efdi.Position{PositionNorth: 1000}})
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)

	_, err = write(&efdi.Time{Start: ok.GetStart(), DataLogValue: []*efdi.DataLogValue{
		{DeviceElementIdRef: &efdi.UID{Number: 1}, ProcessDataDdi: 0x10001},
	}})
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
	require.NotErrorIs(t, err, efdi.ErrInvalidDeviceDescription)

	// Java's LocalDate.ofEpochDay fails on this day, before it adds the task.
	files, err := write(&efdi.Time{Start: &timestamppb.Timestamp{Seconds: 365_242_000_000 * 86400}})
	require.NoError(t, err)
	assert.Len(t, files, 1, "only TASKDATA.XML")
	assert.NotContains(t, string(files["TASKDATA.XML"]), "<TSK")
}

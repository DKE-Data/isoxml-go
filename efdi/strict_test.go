package efdi_test

import (
	"bytes"
	"math"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/DKE-Data/isoxml-go/efdi"
	"github.com/DKE-Data/isoxml-go/isoxml"
)

// The tests in this file hold the conversions to ISO 11783-10 and the EFDI
// model where IO-Tool's Java converter, which the conversions once
// reproduced, gets them wrong, and check that broken input fails.

const oneDLVHeader = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET1"/></TIM>`

func fromFS(t *testing.T, fsys fstest.MapFS) (*efdi.TimeLogSet, error) {
	t.Helper()
	set, err := isoxml.ReadTaskDataSet(fsys)
	require.NoError(t, err)
	return efdi.FromTaskDataSet(set, time.UTC)
}

// withTaskData returns fsys with TASKDATA.XML edited by replacing old with
// replacement.
func withTaskData(t *testing.T, fsys fstest.MapFS, old, replacement string) fstest.MapFS {
	t.Helper()
	td := string(fsys["TASKDATA.XML"].Data)
	require.Contains(t, td, old)
	fsys["TASKDATA.XML"] = &fstest.MapFile{Data: []byte(strings.Replace(td, old, replacement, 1))}
	return fsys
}

const unitDET1 = `<DET A="DET1" B="1" C="1" E="0" F="0"/>`

func TestFromTaskDataSet_CarriesProcessDataProperty(t *testing.T) {
	fsys := withTaskData(t, unitFS(t, oneDLVHeader), unitDET1,
		`<DET A="DET1" B="1" C="1" E="0" F="0"><DOR A="2"/></DET><DPD A="2" B="0001" C="3" D="8"/>`)
	got, err := fromFS(t, fsys)
	require.NoError(t, err)
	dpd := got.DeviceDescription.GetDevice()[0].GetDeviceProcessData()
	require.Len(t, dpd, 1)
	assert.Equal(t, uint32(3), dpd[0].GetDeviceProcessDataProperty())
}

func TestFromTaskDataSet_DeviceValuesKeepTheirWidth(t *testing.T) {
	cases := map[string]string{
		"DET type not a number":   `<DET A="DET2" B="2" C="x" E="0" F="0"/>`,
		"DPD DDI not hexadecimal": `<DPD A="2" B="XYZ" C="0" D="8"/>`,
		"DPD DDI above FFFF":      `<DPD A="2" B="10000" C="0" D="8"/>`,
		"DPT value beyond int32":  `<DPT A="2" B="0001" C="3000000000"/>`,
		"DVP offset beyond int32": `<DVP A="2" B="-3000000000" C="1" D="0"/>`,
	}
	for name, element := range cases {
		t.Run(name, func(t *testing.T) {
			fsys := withTaskData(t, unitFS(t, oneDLVHeader), unitDET1, unitDET1+element)
			_, err := fromFS(t, fsys)
			require.ErrorIs(t, err, efdi.ErrInvalidDeviceDescription)
		})
	}

	attrs := map[string][2]string{
		"VersionMinor":       {`VersionMinor="3"`, `VersionMinor="x"`},
		"DataTransferOrigin": {`DataTransferOrigin="1"`, `DataTransferOrigin="300"`},
		"client NAME":        {`D="A00086000DF95501"`, `D="A00086000DF9550"`},
	}
	_, err := fromFS(t, withTaskData(t, unitFS(t, oneDLVHeader), `C="1"/>`, `C=""/>`))
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog, "TLG C")
	for name, edit := range attrs {
		t.Run(name, func(t *testing.T) {
			_, err := fromFS(t, withTaskData(t, unitFS(t, oneDLVHeader), edit[0], edit[1]))
			require.ErrorIs(t, err, efdi.ErrInvalidDeviceDescription)
		})
	}

	fsys := withTaskData(t, unitFS(t, oneDLVHeader), unitDET1,
		unitDET1+`<DPT A="2" B="0001" C="-2147483648"/><DVP A="3" B="2147483647" C="1" D="0"/>`)
	got, err := fromFS(t, fsys)
	require.NoError(t, err)
	d := got.DeviceDescription.GetDevice()[0]
	assert.Equal(t, int64(math.MinInt32), d.GetDeviceProperty()[0].GetDevicePropertyValue())
	assert.Equal(t, int64(math.MaxInt32), d.GetDeviceValuePresentation()[0].GetOffset())
}

func TestFromTaskDataSet_KeepsTheSignOfIDs(t *testing.T) {
	fsys := unitFS(t, `<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET-1"/></TIM>`)
	fsys = withTaskData(t, fsys, `<DVC A="DVC1"`, `<DVC A="DVC-1"`)
	fsys = withTaskData(t, fsys, `<DET A="DET1"`, `<DET A="DET-1"`)
	got, err := fromFS(t, fsys)
	require.NoError(t, err)
	dvc := got.DeviceDescription.GetDevice()[0]
	assert.Equal(t, int64(-1), dvc.GetDeviceId().GetNumber())
	assert.Equal(t, []string{"DVC-1"}, dvc.GetDeviceId().GetUri())
	assert.Equal(t, int64(-1), dvc.GetDeviceElement()[0].GetDeviceElementId().GetNumber())
	ref := got.TimeLogs[0].TimeLog.GetTime()[0].GetDataLogValue()[0].GetDeviceElementIdRef()
	assert.Equal(t, int64(-1), ref.GetNumber())
}

// fsWithRecords returns a transfer set with one time log of the given
// header and records.
func fsWithRecords(t *testing.T, header string, recs ...*isoxml.TimeLogRecord) fstest.MapFS {
	t.Helper()
	h, err := isoxml.ParseTimeLogHeader(strings.NewReader(header))
	require.NoError(t, err)
	var bin bytes.Buffer
	enc := isoxml.NewTimeLogEncoder(h, &bin)
	for _, r := range recs {
		require.NoError(t, enc.Encode(r))
	}
	require.NoError(t, enc.Flush())
	return fstest.MapFS{
		"TASKDATA.XML": {Data: []byte(unitTaskDataWith(`<TLG A="TLG00001" C="1"/>`))},
		"TLG00001.XML": {Data: []byte(header)},
		"TLG00001.BIN": {Data: bin.Bytes()},
	}
}

func TestFromTaskDataSet_PositionBytesAreUnsigned(t *testing.T) {
	const header = `<TIM A="" D="4"><PTN A="" B="" D="" G=""/></TIM>`
	tt, err := isoxml.TimeLogTimeOf(time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	rec := &isoxml.TimeLogRecord{HasTime: true, Time: tt, Position: isoxml.TimeLogPosition{
		Fields: isoxml.PositionFieldNorth | isoxml.PositionFieldEast | isoxml.PositionFieldStatus | isoxml.PositionFieldSatellites,
		North:  50, East: 8, Status: 255, Satellites: 200,
	}}
	got, err := fromFS(t, fsWithRecords(t, header, rec))
	require.NoError(t, err)
	p := got.TimeLogs[0].TimeLog.GetTime()[0].GetPositionStart()
	assert.Equal(t, efdi.Position_PositionStatus(255), p.GetPositionStatus())
	assert.Equal(t, uint32(200), p.GetNumberOfSatellites())
}

// Each record of unitFS is 20 bytes: time (6), north, east (4 each), the
// value count and one value (5).
const unitRecordSize = 20

func TestFromTaskDataSet_BrokenRecordsFail(t *testing.T) {
	convert := func(t *testing.T, edit func(bin []byte) []byte) error {
		t.Helper()
		fsys := unitFS(t, oneDLVHeader)
		bin := fsys["TLG00001.BIN"].Data
		require.Len(t, bin, 3*unitRecordSize)
		fsys["TLG00001.BIN"] = &fstest.MapFile{Data: edit(bytes.Clone(bin))}
		_, err := fromFS(t, fsys)
		return err
	}
	t.Run("truncated", func(t *testing.T) {
		for _, cut := range []int{2, 9, unitRecordSize - 1} {
			err := convert(t, func(b []byte) []byte { return b[:len(b)-cut] })
			require.ErrorIs(t, err, efdi.ErrInvalidTimeLog, "cut %d", cut)
			assert.ErrorContains(t, err, "TLG00001")
			assert.ErrorContains(t, err, "record 3")
		}
	})
	t.Run("value index without DLV", func(t *testing.T) {
		err := convert(t, func(b []byte) []byte {
			b[unitRecordSize+15] = 5
			return b
		})
		require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
		assert.ErrorContains(t, err, "TLG00001")
		assert.ErrorContains(t, err, "record 2")
	})
	t.Run("bytes that do not form a record", func(t *testing.T) {
		err := convert(t, func(b []byte) []byte {
			return append(append(b[:unitRecordSize:unitRecordSize], 0xFF, 0xFF, 0xFF), b[unitRecordSize:]...)
		})
		require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
		assert.ErrorContains(t, err, "TLG00001")
		assert.ErrorContains(t, err, "record 2")
	})
}

// A time log is read by its layout: a record more than three days after
// the previous one, or earlier than it, is a valid record, which the
// decoder's resynchronisation (as IO-Tool's Java decoder does it) would
// take for damage.
func TestFromTaskDataSet_RecordTimesNeedNotIncrease(t *testing.T) {
	const header = `<TIM A="" D="4"><PTN A="" B="" D=""/><DLV A="0001" B="" C="DET1"/></TIM>`
	h, err := isoxml.ParseTimeLogHeader(strings.NewReader(header))
	require.NoError(t, err)
	day := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	var recs []*isoxml.TimeLogRecord
	for i, at := range []time.Time{day, day.AddDate(0, 0, 4), day.AddDate(0, 0, 4).Add(-2 * time.Hour), day.AddDate(0, 0, 3), day} {
		tt, err := isoxml.TimeLogTimeOf(at)
		require.NoError(t, err)
		recs = append(recs, &isoxml.TimeLogRecord{HasTime: true, Time: tt, Position: isoxml.TimeLogPosition{
			Fields: h.Logged, North: 50, East: 8, Status: uint8(i),
		}, Values: []isoxml.TimeLogValue{{Index: 0, DDI: 1, Raw: int32(i)}}})
	}
	got, err := fromFS(t, fsWithRecords(t, header, recs...))
	require.NoError(t, err)
	times := got.TimeLogs[0].TimeLog.GetTime()
	require.Len(t, times, len(recs))
	for i, tim := range times {
		assert.Equal(t, int64(i), tim.GetDataLogValue()[0].GetProcessDataValue())
	}
	assert.True(t, day.AddDate(0, 0, 4).Add(-2*time.Hour).Equal(times[2].GetStart().AsTime()))

	fsys := fsWithRecords(t, header, recs...)
	bin := fsys["TLG00001.BIN"].Data
	fsys["TLG00001.BIN"] = &fstest.MapFile{Data: bin[:len(bin)-1]}
	_, err = fromFS(t, fsys)
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
	assert.ErrorContains(t, err, "record 5 at byte 84", "records of 21 bytes")
}

// A DLV that refers to a missing device element fails the conversion,
// whether the set has one time log or more.
func TestFromTaskDataSet_MissingDeviceElementFails(t *testing.T) {
	const missing = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET9"/></TIM>`
	for _, headers := range [][]string{{missing}, {oneDLVHeader, missing}, {missing, oneDLVHeader}} {
		_, err := efdi.FromTaskDataSet(unitSet(t, headers...), time.UTC)
		require.ErrorIs(t, err, efdi.ErrInvalidReference)
		assert.ErrorContains(t, err, "DET9")
	}
}

func TestFromTaskDataSet_ParameterGroupWithoutItsAttributesFails(t *testing.T) {
	const withoutBits = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="DFFE" B="" C="DET1" D="61184"/></TIM>`
	_, err := efdi.FromTaskDataSet(unitSet(t, withoutBits), time.UTC)
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
	assert.ErrorContains(t, err, "TLG00001")
	assert.ErrorContains(t, err, "DLV 0")
}

func TestFromTaskDataSet_EmptyBinaryFileIsAnEmptyTimeLog(t *testing.T) {
	fsys := fstest.MapFS{
		"TASKDATA.XML": {Data: []byte(unitTaskDataWith(`<TLG A="TLG00001" C="1"/>`))},
		"TLG00001.XML": {Data: []byte(`<TIM A="" D="4"><PTN A="" B=""/></TIM>`)},
		"TLG00001.BIN": {Data: nil},
	}
	got, err := fromFS(t, fsys)
	require.NoError(t, err)
	require.Len(t, got.TimeLogs, 1)
	assert.Equal(t, "TLG00001", got.TimeLogs[0].TimeLog.GetFilename())
	assert.Equal(t, efdi.TimeLog_C_BINARY_TIMELOG, got.TimeLogs[0].TimeLog.GetTimeLogType(), "TLG C")
	assert.Empty(t, got.TimeLogs[0].TimeLog.GetTime())
}

// strictDevice is a valid device with two device elements, numbered 1 and
// 2, whose value presentation, process data and property the tests change.
func strictDevice() *efdi.Device {
	return &efdi.Device{
		DeviceId: &efdi.UID{Number: 1}, ClientName: make([]byte, 8), DeviceLocalizationLabel: make([]byte, 7),
		DeviceValuePresentation: []*efdi.DeviceValuePresentation{{DeviceValuePresentationObjectId: 1, Scale: 1}},
		DeviceProcessData: []*efdi.DeviceProcessData{
			{DeviceProcessDataObjectId: 10, DeviceProcessDataDdi: 1, DeviceProcessDataProperty: 1, DeviceProcessDataTriggerMethods: 8,
				DeviceProcessDataDesignator: "Rate", DeviceValuePresentationObjectId: 1},
		},
		DeviceProperty: []*efdi.DeviceProperty{{DevicePropertyObjectId: 20, DevicePropertyDdi: 0x86, DevicePropertyValue: 5}},
		DeviceElement: []*efdi.DeviceElement{
			{DeviceElementId: &efdi.UID{Number: 1}, DeviceElementObjectId: 30, DeviceElementType: efdi.DeviceElement_C_DEVICE,
				DeviceObjectReference: []*efdi.DeviceObjectReference{{DeviceObjectId: 10}, {DeviceObjectId: 20}}},
			{DeviceElementId: &efdi.UID{Number: 2}, DeviceElementObjectId: 31, DeviceElementType: efdi.DeviceElement_C_FUNCTION,
				DeviceElementNumber: 1, ParentObjectId: 30},
		},
	}
}

// writtenSet is the ISOXML set WriteISOXMLZip writes.
type writtenSet struct {
	files map[string][]byte
	td    *isoxml.ISO11783TaskData
}

func writeStrict(t *testing.T, d *efdi.Device, times ...*efdi.Time) (*writtenSet, error) {
	t.Helper()
	set := &efdi.TimeLogSet{DeviceDescription: &efdi.ISO11783_TaskData{Device: []*efdi.Device{d}}}
	if len(times) > 0 {
		set.TimeLogs = []*efdi.TimeLogFile{{Name: "TLG00001.bin", TimeLog: &efdi.TimeLog{Filename: "TLG00001", Time: times}}}
	}
	var buf bytes.Buffer
	if err := set.WriteISOXMLZip(&buf); err != nil {
		return nil, err
	}
	var streamed bytes.Buffer
	require.NoError(t, set.Stream().WriteISOXMLZip(t.Context(), &streamed))
	files := zipFiles(t, buf.Bytes())
	assert.Equal(t, files, zipFiles(t, streamed.Bytes()), "streamed output")
	td, err := isoxml.UnmarshalTaskData(files["TASKDATA.XML"])
	require.NoError(t, err)
	return &writtenSet{files: files, td: td}, nil
}

// records decodes the time log TLG00001 of the set.
func (s *writtenSet) records(t *testing.T) (*isoxml.TimeLogHeader, []*isoxml.TimeLogRecord) {
	t.Helper()
	h, err := isoxml.ParseTimeLogHeader(bytes.NewReader(s.files["TLG00001.XML"]))
	require.NoError(t, err)
	var recs []*isoxml.TimeLogRecord
	for rec, err := range isoxml.NewTimeLogDecoder(h, bytes.NewReader(s.files["TLG00001.BIN"])).Records() {
		require.NoError(t, err)
		require.Empty(t, rec.Issue)
		recs = append(recs, rec)
	}
	return h, recs
}

var strictStart = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

func timeAt(s int, pos *efdi.Position, values ...*efdi.DataLogValue) *efdi.Time {
	return &efdi.Time{Start: timestamppb.New(strictStart.Add(time.Duration(s) * time.Second)), PositionStart: pos, DataLogValue: values}
}

func value(det int64, ddi uint32, v int64) *efdi.DataLogValue {
	return &efdi.DataLogValue{DeviceElementIdRef: &efdi.UID{Number: det}, ProcessDataDdi: ddi, ProcessDataValue: v}
}

// A device element refers to each process data DDI once and to each
// object once; process data that agree in everything but the DDI are all
// referred to.
func TestWriteISOXML_DeviceObjectReferencesByDDI(t *testing.T) {
	d := strictDevice()
	d.DeviceProcessData = append(d.DeviceProcessData,
		&efdi.DeviceProcessData{DeviceProcessDataObjectId: 11, DeviceProcessDataDdi: 2, DeviceProcessDataProperty: 1,
			DeviceProcessDataTriggerMethods: 8, DeviceProcessDataDesignator: "Rate", DeviceValuePresentationObjectId: 1},
		&efdi.DeviceProcessData{DeviceProcessDataObjectId: 12, DeviceProcessDataDdi: 1, DeviceProcessDataDesignator: "Rate again"},
	)
	d.DeviceElement[0].DeviceObjectReference = []*efdi.DeviceObjectReference{
		{DeviceObjectId: 10}, {DeviceObjectId: 11}, {DeviceObjectId: 12}, {DeviceObjectId: 20}, {DeviceObjectId: 20},
	}
	got, err := writeStrict(t, d)
	require.NoError(t, err)
	dvc := got.td.Device[0]
	var refs []string
	for _, dor := range dvc.DeviceElement[0].DeviceObjectReference {
		for _, dpd := range dvc.DeviceProcessData {
			if dpd.DeviceProcessDataObjectId == dor.DeviceObjectId {
				refs = append(refs, "DPD "+dpd.DeviceProcessDataDDI)
			}
		}
		for _, dpt := range dvc.DeviceProperty {
			if dpt.DevicePropertyObjectId == dor.DeviceObjectId {
				refs = append(refs, "DPT "+dpt.DevicePropertyDDI)
			}
		}
	}
	assert.Equal(t, []string{"DPD 0001", "DPD 0002", "DPT 0086"}, refs)
	assert.Equal(t, isoxml.DeviceProcessDataProperty(1), dvc.DeviceProcessData[0].DeviceProcessDataProperty)
}

// Columns are told apart by device element and DDI: (1, 2) and (2, 1)
// have the same XOR, which IO-Tool's Java converter merged.
func TestWriteISOXML_ColumnsByDeviceElementAndDDI(t *testing.T) {
	got, err := writeStrict(t, strictDevice(), timeAt(0, nil, value(1, 2, 10), value(2, 1, 20)))
	require.NoError(t, err)
	h, recs := got.records(t)
	require.Len(t, h.DataLogValues, 2)
	assert.Equal(t, "0002", h.DataLogValues[0].ProcessDataDDI)
	assert.Equal(t, "0001", h.DataLogValues[1].ProcessDataDDI)
	assert.NotEqual(t, h.DataLogValues[0].DeviceElementIdRef, h.DataLogValues[1].DeviceElementIdRef)
	require.Len(t, recs, 1)
	v0, _ := recs[0].Value(0)
	v1, _ := recs[0].Value(1)
	assert.Equal(t, []int32{10, 20}, []int32{v0, v1})
}

func TestWriteISOXML_ValuesKeepTheirWidth(t *testing.T) {
	t.Run("offset", func(t *testing.T) {
		d := strictDevice()
		d.DeviceValuePresentation[0].Offset = 5_000_000_000
		_, err := writeStrict(t, d)
		require.ErrorIs(t, err, efdi.ErrInvalidDeviceDescription)
	})
	t.Run("property value", func(t *testing.T) {
		d := strictDevice()
		d.DeviceProperty[0].DevicePropertyValue = math.MinInt32 - 1
		_, err := writeStrict(t, d)
		require.ErrorIs(t, err, efdi.ErrInvalidDeviceDescription)
	})
	t.Run("logged value", func(t *testing.T) {
		_, err := writeStrict(t, strictDevice(), timeAt(0, nil), timeAt(1, nil, value(1, 1, 5_000_000_000)))
		require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
		assert.ErrorContains(t, err, "record 2")
	})
	t.Run("altitude", func(t *testing.T) {
		_, err := writeStrict(t, strictDevice(), timeAt(0, &efdi.Position{PositionUp: math.MaxInt32 + 1}))
		require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
	})
	t.Run("in range", func(t *testing.T) {
		d := strictDevice()
		d.DeviceValuePresentation[0].Offset = math.MinInt32
		d.DeviceProperty[0].DevicePropertyValue = math.MaxInt32
		got, err := writeStrict(t, d, timeAt(0, &efdi.Position{PositionUp: 3_000_000}, value(1, 1, math.MinInt32)))
		require.NoError(t, err)
		assert.Equal(t, int64(math.MinInt32), got.td.Device[0].DeviceValuePresentation[0].Offset)
		assert.Equal(t, int64(math.MaxInt32), got.td.Device[0].DeviceProperty[0].DevicePropertyValue)
		_, recs := got.records(t)
		assert.Equal(t, int32(3_000_000), recs[0].Position.Up, "EFDI's altitude is in millimetres, as the TLG's")
		v, _ := recs[0].Value(0)
		assert.Equal(t, int32(math.MinInt32), v)
	})
}

func TestWriteISOXML_PositionStatusAsRecorded(t *testing.T) {
	status := func(s efdi.Position_PositionStatus) *efdi.Position {
		return &efdi.Position{PositionNorth: 50, PositionEast: 8, PositionStatus: s}
	}
	got, err := writeStrict(t, strictDevice(),
		timeAt(0, status(efdi.Position_D_RTK_FINTEGER)), timeAt(1, status(9)), timeAt(2, status(efdi.Position_D_GNSS)))
	require.NoError(t, err)
	h, recs := got.records(t)
	assert.True(t, h.Logged.Has(isoxml.PositionFieldStatus), "a status that varies is logged")
	var statuses []uint8
	for _, r := range recs {
		statuses = append(statuses, r.Position.Status)
	}
	assert.Equal(t, []uint8{4, 9, 1}, statuses)

	got, err = writeStrict(t, strictDevice(), timeAt(0, status(9)), timeAt(1, status(9)))
	require.NoError(t, err)
	h, _ = got.records(t)
	assert.False(t, h.Logged.Has(isoxml.PositionFieldStatus))
	assert.Equal(t, uint8(9), h.Fixed.Status, "a status that does not vary is fixed in the header, as recorded")

	_, err = writeStrict(t, strictDevice(), timeAt(0, status(300)))
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
}

func TestWriteISOXML_DanglingDeviceElementFails(t *testing.T) {
	_, err := writeStrict(t, strictDevice(), timeAt(0, nil, value(1, 1, 1)), timeAt(1, nil, value(999, 1, 1)))
	require.ErrorIs(t, err, efdi.ErrInvalidReference)
	assert.ErrorContains(t, err, "999")

	_, err = writeStrict(t, strictDevice(), timeAt(0, nil, &efdi.DataLogValue{ProcessDataDdi: 1}))
	require.ErrorIs(t, err, efdi.ErrInvalidReference)
}

// TLG B is the length of the binary file, also when a record logs a value
// twice (the later one is written).
func TestWriteISOXML_TimeLogLengthIsTheFileLength(t *testing.T) {
	pos := &efdi.Position{PositionNorth: 50, PositionEast: 8, PositionUp: 100}
	got, err := writeStrict(t, strictDevice(),
		timeAt(0, pos, value(1, 1, 1), value(1, 1, 2), value(2, 1, 3)), timeAt(1, pos, value(1, 1, 4)))
	require.NoError(t, err)
	tlg := got.td.Task[0].TimeLog[0]
	assert.Equal(t, uint64(len(got.files["TLG00001.BIN"])), tlg.Filelength)
	_, recs := got.records(t)
	v, _ := recs[0].Value(0)
	assert.Equal(t, int32(2), v)
}

// Coordinates round to the 10⁻⁷ degrees of the binary file, so a
// coordinate read from one is written back unchanged.
func TestWriteISOXML_CoordinatesRound(t *testing.T) {
	north, east := 52.123456789, float64(-71234567)*1e-7
	got, err := writeStrict(t, strictDevice(), timeAt(0, &efdi.Position{PositionNorth: north, PositionEast: east}))
	require.NoError(t, err)
	_, recs := got.records(t)
	assert.InDelta(t, 52.1234568, recs[0].Position.North, 1e-12)
	assert.InDelta(t, -7.1234567, recs[0].Position.East, 1e-12)
}

func TestWriteISOXML_TimeOutsideTheTimeLogRangeFails(t *testing.T) {
	before1980 := &efdi.Time{Start: timestamppb.New(time.Date(1979, 12, 31, 23, 59, 59, 0, time.UTC))}
	_, err := writeStrict(t, strictDevice(), timeAt(0, nil), before1980)
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
	assert.ErrorContains(t, err, "record 2")

	first := &efdi.Time{Start: timestamppb.New(time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC))}
	_, err = writeStrict(t, strictDevice(), first)
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
}

func TestWriteISOXML_DanglingDeviceObjectsFail(t *testing.T) {
	cases := map[string]func(d *efdi.Device){
		"process data presentation": func(d *efdi.Device) { d.DeviceProcessData[0].DeviceValuePresentationObjectId = 99 },
		"property presentation":     func(d *efdi.Device) { d.DeviceProperty[0].DeviceValuePresentationObjectId = 99 },
		"reference to a missing object": func(d *efdi.Device) {
			root := d.DeviceElement[0]
			root.DeviceObjectReference = append(root.DeviceObjectReference, &efdi.DeviceObjectReference{DeviceObjectId: 77})
		},
		"reference to a value presentation": func(d *efdi.Device) {
			root := d.DeviceElement[0]
			root.DeviceObjectReference = append(root.DeviceObjectReference, &efdi.DeviceObjectReference{DeviceObjectId: 1})
		},
		"missing parent":          func(d *efdi.Device) { d.DeviceElement[1].ParentObjectId = 99 },
		"duplicate object ID":     func(d *efdi.Device) { d.DeviceProperty[0].DevicePropertyObjectId = 10 },
		"duplicate element UID":   func(d *efdi.Device) { d.DeviceElement[1].DeviceElementId = &efdi.UID{Number: 1} },
		"element without its UID": func(d *efdi.Device) { d.DeviceElement[1].DeviceElementId = nil },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			d := strictDevice()
			breakIt(d)
			_, err := writeStrict(t, d)
			require.ErrorIs(t, err, efdi.ErrInvalidDeviceDescription)
		})
	}

	t.Run("null value presentation", func(t *testing.T) {
		d := strictDevice()
		d.DeviceProcessData[0].DeviceValuePresentationObjectId = 65535
		d.DeviceProperty[0].DeviceValuePresentationObjectId = 65535
		got, err := writeStrict(t, d)
		require.NoError(t, err, "65535 is ISO 11783-10's null object ID")
		assert.Zero(t, got.td.Device[0].DeviceProcessData[0].DeviceValuePresentationObjectId)
		assert.Zero(t, got.td.Device[0].DeviceProperty[0].DeviceValuePresentationObjectId)
	})

	t.Run("parent after its child", func(t *testing.T) {
		d := strictDevice()
		d.DeviceElement[0].ParentObjectId = 31
		d.DeviceElement[1].ParentObjectId = 0
		d.DeviceElement[0].DeviceElementType, d.DeviceElement[1].DeviceElementType = efdi.DeviceElement_C_FUNCTION, efdi.DeviceElement_C_DEVICE
		got, err := writeStrict(t, d)
		require.NoError(t, err)
		dets := got.td.Device[0].DeviceElement
		assert.Equal(t, dets[1].DeviceElementObjectId, dets[0].ParentObjectId)
	})
}

func exportSet() *efdi.TimeLogSet {
	log := func(name string, typ efdi.TimeLog_TimeLogType, n int) *efdi.TimeLogFile {
		tl := &efdi.TimeLog{Filename: name, TimeLogType: typ, Filelength: 1234}
		for i := range n {
			tl.Time = append(tl.Time, timeAt(i, &efdi.Position{PositionNorth: float64(i)}))
		}
		return &efdi.TimeLogFile{Name: "dir/" + name + ".bin", TimeLog: tl}
	}
	return &efdi.TimeLogSet{
		DeviceDescription: &efdi.ISO11783_TaskData{Device: []*efdi.Device{strictDevice()}},
		TimeLogs:          []*efdi.TimeLogFile{log("TLG00002", 1, 3), log("TLG00001", 1, 3)},
	}
}

// norths returns the north of each record of each time log of the export.
func norths(t *testing.T, s *efdi.TimeLogSet, opts efdi.ExportOptions) map[string][]float64 {
	t.Helper()
	got, err := s.Export(opts)
	require.NoError(t, err)
	var mem, streamed bytes.Buffer
	require.NoError(t, got.WriteZip(&mem))
	require.NoError(t, s.Stream().ExportZip(t.Context(), &streamed, opts))
	assert.Equal(t, zipFiles(t, mem.Bytes()), zipFiles(t, streamed.Bytes()), "streamed export")
	out := map[string][]float64{}
	for _, f := range got.TimeLogs {
		out[f.Name] = []float64{}
		for _, tim := range f.TimeLog.GetTime() {
			out[f.Name] = append(out[f.Name], tim.GetPositionStart().GetPositionNorth())
		}
	}
	return out
}

func TestExport_SkipAlone(t *testing.T) {
	assert.Equal(t, map[string][]float64{"dir/TLG00002.bin": {1, 2}, "dir/TLG00001.bin": {1, 2}},
		norths(t, exportSet(), efdi.ExportOptions{Skip: 1}))
	assert.Equal(t, map[string][]float64{"dir/TLG00002.bin": {}, "dir/TLG00001.bin": {}},
		norths(t, exportSet(), efdi.ExportOptions{Skip: 5}))
}

func TestExport_SkipPerTimeLog(t *testing.T) {
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	assert.Equal(t, map[string][]float64{"TLG00001.bin": {2}, "TLG00002.bin": {2}},
		norths(t, exportSet(), efdi.ExportOptions{Skip: 2, ReplaceTime: &at}))
	assert.Equal(t, map[string][]float64{"TLG00001.bin": {}, "TLG00002.bin": {}},
		norths(t, exportSet(), efdi.ExportOptions{Skip: 3, ReplaceTime: &at}),
		"a time log that Skip empties is exported without records")
	assert.Equal(t, map[string][]float64{"TLG00001.bin": {}},
		norths(t, exportSet(), efdi.ExportOptions{TimeLog: "dir/TLG00001.bin", Skip: 7}))

	got, err := exportSet().Export(efdi.ExportOptions{Skip: 1, ReplaceTime: &at})
	require.NoError(t, err)
	require.Len(t, got.TimeLogs, 2)
	first, second := got.TimeLogs[0].TimeLog, got.TimeLogs[1].TimeLog
	assert.True(t, at.Equal(first.GetTime()[0].GetStart().AsTime()))
	assert.True(t, at.Add(time.Second).Equal(second.GetTime()[0].GetStart().AsTime()),
		"the next time log starts at the last start of the one before")
	assert.Equal(t, efdi.TimeLog_TimeLogType(1), second.GetTimeLogType(), "moving keeps the other fields")
	assert.Equal(t, uint64(1234), second.GetFilelength())
}

// A time log that Skip empties moves nothing; the next one starts where
// the one before the empty one ended, or at ReplaceTime after an emptied
// first one.
func TestExport_ReplaceTimeAcrossAnEmptiedTimeLog(t *testing.T) {
	log := func(name string, n int) *efdi.TimeLogFile {
		tl := &efdi.TimeLog{Filename: name}
		for i := range n {
			tl.Time = append(tl.Time, timeAt(10*i, &efdi.Position{PositionNorth: float64(i)}))
		}
		return &efdi.TimeLogFile{Name: name + ".bin", TimeLog: tl}
	}
	at := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	opts := efdi.ExportOptions{Skip: 1, ReplaceTime: &at}
	starts := func(logs ...*efdi.TimeLogFile) [][]time.Duration {
		set := &efdi.TimeLogSet{DeviceDescription: &efdi.ISO11783_TaskData{}, TimeLogs: logs}
		norths(t, set, opts) // the streamed export equals the in-memory one
		got, err := set.Export(opts)
		require.NoError(t, err)
		var out [][]time.Duration
		for _, f := range got.TimeLogs {
			var d []time.Duration
			for _, tim := range f.TimeLog.GetTime() {
				d = append(d, tim.GetStart().AsTime().Sub(at))
			}
			out = append(out, d)
		}
		return out
	}
	assert.Equal(t, [][]time.Duration{{0, 10 * time.Second}, nil, {10 * time.Second, 20 * time.Second}},
		starts(log("TLG00001", 3), log("TLG00002", 1), log("TLG00003", 3)))
	assert.Equal(t, [][]time.Duration{nil, {0, 10 * time.Second}},
		starts(log("TLG00001", 1), log("TLG00002", 3)))
}

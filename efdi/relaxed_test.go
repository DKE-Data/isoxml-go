package efdi_test

import (
	"bytes"
	"errors"
	"math"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/DKE-Data/isoxml-go/efdi"
	"github.com/DKE-Data/isoxml-go/isoxml"
)

// The tests in this file hold the relaxed mode: each strict error of the
// conversions becomes a skip with a warning that names where it is.

// relaxedFromFS converts the set in fsys to EFDI in relaxed mode, checks
// that the streaming conversion writes the same zip with the same
// warnings, and returns the set and the warnings.
func relaxedFromFS(t *testing.T, fsys fstest.MapFS) (*efdi.TimeLogSet, *efdi.Warnings, error) {
	t.Helper()
	set, err := isoxml.ReadTaskDataSet(fsys)
	require.NoError(t, err)
	var w efdi.Warnings
	got, err := efdi.FromTaskDataSet(set, time.UTC, efdi.Relaxed(&w))

	var ws efdi.Warnings
	stream, serr := efdi.StreamTaskDataSet(t.Context(), set, time.UTC, efdi.Relaxed(&ws))
	if err != nil {
		require.Error(t, serr)
		assert.Equal(t, err.Error(), serr.Error())
		return nil, &w, err
	}
	require.NoError(t, serr)
	var mem, streamed bytes.Buffer
	require.NoError(t, got.WriteZip(&mem))
	require.NoError(t, stream.ExportZip(t.Context(), &streamed, efdi.ExportOptions{}))
	assert.Equal(t, zipFiles(t, mem.Bytes()), zipFiles(t, streamed.Bytes()), "streamed zip")
	assert.Equal(t, w.List(), ws.List(), "streamed warnings")
	return got, &w, nil
}

// requireWarning checks that w holds exactly one warning, of the given
// kind and location, whose error wraps target, and returns it.
func requireWarning(t *testing.T, w *efdi.Warnings, want efdi.Warning, target error) efdi.Warning { //nolint:gocritic // a literal per call.
	t.Helper()
	list := w.List()
	require.Len(t, list, 1, "warnings:\n%s", w)
	got := list[0]
	require.ErrorIs(t, got.Err, target)
	want.Err = got.Err
	assert.Equal(t, want, got)
	return got
}

func TestRelaxed_TruncatedRecordIsSkipped(t *testing.T) {
	fsys := unitFS(t, oneDLVHeader)
	bin := fsys["TLG00001.BIN"].Data
	fsys["TLG00001.BIN"] = &fstest.MapFile{Data: bin[:len(bin)-9]}
	_, err := fromFS(t, fsys)
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog, "strict")

	got, w, err := relaxedFromFS(t, fsys)
	require.NoError(t, err)
	assert.Len(t, got.TimeLogs[0].TimeLog.GetTime(), 2)
	x := requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningSkippedRecord, File: "TLG00001.BIN", TimeLog: "TLG00001", Record: 3,
	}, efdi.ErrInvalidTimeLog)
	assert.Contains(t, x.String(), "skipped record, TLG00001.BIN, time log TLG00001, record 3: ")
	assert.Contains(t, x.String(), "at byte 40")
}

func TestRelaxed_RecordWithAValueIndexTheHeaderLacksIsSkipped(t *testing.T) {
	fsys := unitFS(t, oneDLVHeader)
	bin := bytes.Clone(fsys["TLG00001.BIN"].Data)
	bin[unitRecordSize+15] = 5
	fsys["TLG00001.BIN"] = &fstest.MapFile{Data: bin}

	got, w, err := relaxedFromFS(t, fsys)
	require.NoError(t, err)
	times := got.TimeLogs[0].TimeLog.GetTime()
	require.Len(t, times, 2)
	assert.Equal(t, int64(1780315200), times[0].GetStart().GetSeconds())
	assert.Equal(t, int64(1780315202), times[1].GetStart().GetSeconds(), "record 3 follows record 1")
	requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningSkippedRecord, File: "TLG00001.BIN", TimeLog: "TLG00001", Record: 2,
	}, efdi.ErrInvalidTimeLog)
}

func TestRelaxed_DLVWithAMissingDeviceElementIsSkipped(t *testing.T) {
	const header = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET1"/><DLV A="0002" B="" C="DET9"/></TIM>`
	tt, err := isoxml.TimeLogTimeOf(time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	rec := &isoxml.TimeLogRecord{HasTime: true, Time: tt, Position: isoxml.TimeLogPosition{
		Fields: isoxml.PositionFieldNorth | isoxml.PositionFieldEast, North: 50, East: 8,
	}, Values: []isoxml.TimeLogValue{{Index: 0, DDI: 1, Raw: 7}, {Index: 1, DDI: 2, Raw: 8}}}
	fsys := fsWithRecords(t, header, rec, rec)
	fsys["TASKDATA.XML"] = &fstest.MapFile{Data: []byte(unitTaskDataWith(`<TLG A="TLG00001" C="1"/>`))}
	_, err = fromFS(t, fsys)
	require.ErrorIs(t, err, efdi.ErrInvalidReference, "strict")

	got, w, err := relaxedFromFS(t, fsys)
	require.NoError(t, err)
	for _, tim := range got.TimeLogs[0].TimeLog.GetTime() {
		require.Len(t, tim.GetDataLogValue(), 1)
		assert.Equal(t, uint32(1), tim.GetDataLogValue()[0].GetProcessDataDdi())
		assert.Equal(t, int64(7), tim.GetDataLogValue()[0].GetProcessDataValue())
	}
	require.Len(t, got.DeviceDescription.GetDevice(), 1, "only the device the kept DLV refers to")
	x := requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningSkippedValue, File: "TLG00001.XML", TimeLog: "TLG00001", Element: "DLV 1",
	}, efdi.ErrInvalidReference)
	assert.ErrorContains(t, x.Err, `"DET9"`)
}

func TestRelaxed_ParameterGroupDLVWithoutItsAttributesIsSkipped(t *testing.T) {
	const withoutBits = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="DFFE" B="" C="DET1" D="61184"/></TIM>`
	got, w, err := relaxedFromFS(t, unitFS(t, withoutBits))
	require.NoError(t, err)
	times := got.TimeLogs[0].TimeLog.GetTime()
	require.Len(t, times, 3)
	assert.Empty(t, times[0].GetDataLogValue())
	assert.InDelta(t, 50, times[0].GetPositionStart().GetPositionNorth(), 1e-9)
	requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningSkippedValue, File: "TLG00001.XML", TimeLog: "TLG00001", Element: "DLV 0",
	}, efdi.ErrInvalidTimeLog)
}

func TestRelaxed_TimeLogTypeThatIsNotANumberIsDropped(t *testing.T) {
	fsys := withTaskData(t, unitFS(t, oneDLVHeader), `C="1"/>`, `C=""/>`)
	got, w, err := relaxedFromFS(t, fsys)
	require.NoError(t, err)
	assert.Equal(t, efdi.TimeLog_C_NOTSET, got.TimeLogs[0].TimeLog.GetTimeLogType())
	assert.Len(t, got.TimeLogs[0].TimeLog.GetTime(), 3)
	requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningDroppedAttribute, File: "TASKDATA.XML", TimeLog: "TLG00001", Element: "TLG C",
	}, efdi.ErrInvalidTimeLog)
}

func TestRelaxed_ISOXMLDeviceDescriptionOutOfRange(t *testing.T) {
	skipped := map[string]struct {
		element, warned string
	}{
		"DPD DDI not hexadecimal": {`<DPD A="2" B="XYZ" C="0" D="8"/>`, "DVC1 DPD 2"},
		"DPD DDI above FFFF":      {`<DPD A="2" B="10000" C="0" D="8"/>`, "DVC1 DPD 2"},
		"DPT value beyond int32":  {`<DPT A="2" B="0001" C="3000000000"/>`, "DVC1 DPT 2"},
		"DVP offset beyond int32": {`<DVP A="2" B="-3000000000" C="1" D="0"/>`, "DVC1 DVP 2"},
	}
	for name, c := range skipped {
		t.Run(name, func(t *testing.T) {
			fsys := withTaskData(t, unitFS(t, oneDLVHeader), unitDET1, unitDET1+c.element)
			got, w, err := relaxedFromFS(t, fsys)
			require.NoError(t, err)
			d := got.DeviceDescription.GetDevice()[0]
			assert.Empty(t, d.GetDeviceProcessData())
			assert.Empty(t, d.GetDeviceProperty())
			assert.Empty(t, d.GetDeviceValuePresentation())
			assert.Len(t, d.GetDeviceElement(), 1)
			assert.Len(t, got.TimeLogs[0].TimeLog.GetTime(), 3)
			requireWarning(t, w, efdi.Warning{Kind: efdi.WarningSkippedElement, File: "TASKDATA.XML", Element: c.warned},
				efdi.ErrInvalidDeviceDescription)
		})
	}

	dropped := map[string]struct {
		old, replacement, warned string
		check                    func(t *testing.T, dd *efdi.ISO11783_TaskData)
	}{
		"VersionMinor": {`VersionMinor="3"`, `VersionMinor="x"`, "ISO11783_TaskData VersionMinor",
			func(t *testing.T, dd *efdi.ISO11783_TaskData) { t.Helper(); assert.Zero(t, dd.GetVersionMinor()) }},
		"DataTransferOrigin": {`DataTransferOrigin="1"`, `DataTransferOrigin="300"`, "ISO11783_TaskData DataTransferOrigin",
			func(t *testing.T, dd *efdi.ISO11783_TaskData) { t.Helper(); assert.Zero(t, dd.GetDataTransferOrigin()) }},
		"client NAME": {`D="A00086000DF95501"`, `D="A00086000DF9550"`, "DVC1 D",
			func(t *testing.T, dd *efdi.ISO11783_TaskData) {
				t.Helper()
				assert.Empty(t, dd.GetDevice()[0].GetClientName())
			}},
		"DET type": {`<DET A="DET1" B="1" C="1"`, `<DET A="DET1" B="1" C="x"`, "DET1 C",
			func(t *testing.T, dd *efdi.ISO11783_TaskData) {
				t.Helper()
				assert.Zero(t, dd.GetDevice()[0].GetDeviceElement()[0].GetDeviceElementType())
			}},
	}
	for name, c := range dropped {
		t.Run(name, func(t *testing.T) {
			got, w, err := relaxedFromFS(t, withTaskData(t, unitFS(t, oneDLVHeader), c.old, c.replacement))
			require.NoError(t, err)
			c.check(t, got.DeviceDescription)
			assert.Len(t, got.TimeLogs[0].TimeLog.GetTime(), 3)
			requireWarning(t, w, efdi.Warning{Kind: efdi.WarningDroppedAttribute, File: "TASKDATA.XML", Element: c.warned},
				efdi.ErrInvalidDeviceDescription)
		})
	}
}

func TestRelaxed_DuplicateTimeLogNamesKeepTheFirst(t *testing.T) {
	fsys := unitFS(t, oneDLVHeader)
	fsys = withTaskData(t, fsys, `</TSK>`, `</TSK><TSK A="TSK2" G="4"><TLG A="TLG00001" C="1"/></TSK>`)
	_, err := fromFS(t, fsys)
	require.ErrorIs(t, err, efdi.ErrDuplicateTimeLog, "strict")

	got, w, err := relaxedFromFS(t, fsys)
	require.NoError(t, err)
	require.Len(t, got.TimeLogs, 1)
	assert.Len(t, got.TimeLogs[0].TimeLog.GetTime(), 3)
	requireWarning(t, w, efdi.Warning{Kind: efdi.WarningSkippedTimeLog, File: "TLG00001.bin", TimeLog: "TLG00001"},
		efdi.ErrDuplicateTimeLog)

	// An export names the time logs <Filename>.bin.
	set := exportSet()
	set.TimeLogs[0].TimeLog.Filename = "TLG00001"
	replace := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	opts := efdi.ExportOptions{ReplaceTime: &replace}
	require.ErrorIs(t, set.Stream().ExportZip(t.Context(), &bytes.Buffer{}, opts), efdi.ErrDuplicateTimeLog, "strict")
	var ew efdi.Warnings
	var out bytes.Buffer
	require.NoError(t, set.Stream(efdi.Relaxed(&ew)).ExportZip(t.Context(), &out, opts))
	exported, err := efdi.ReadTimeLogSetZip(bytes.NewReader(out.Bytes()), int64(out.Len()))
	require.NoError(t, err)
	require.Len(t, exported.TimeLogs, 1)
	assert.Equal(t, "TLG00001.bin", exported.TimeLogs[0].Name)
	assert.Len(t, exported.TimeLogs[0].TimeLog.GetTime(), 3)
	requireWarning(t, &ew, efdi.Warning{Kind: efdi.WarningSkippedTimeLog, File: "TLG00001.bin", TimeLog: "TLG00001"},
		efdi.ErrDuplicateTimeLog)
}

func TestRelaxed_TimeLogWithAMissingFileIsSkipped(t *testing.T) {
	fsys := unitFS(t, oneDLVHeader, oneDLVHeader)
	delete(fsys, "TLG00002.BIN")
	_, err := fromFS(t, fsys)
	require.ErrorIs(t, err, isoxml.ErrMissingFile, "strict")

	got, w, err := relaxedFromFS(t, fsys)
	require.NoError(t, err)
	require.Len(t, got.TimeLogs, 1)
	assert.Equal(t, "TLG00001.bin", got.TimeLogs[0].Name)
	requireWarning(t, w, efdi.Warning{Kind: efdi.WarningSkippedTimeLog, TimeLog: "TLG00002"}, isoxml.ErrMissingFile)
}

func TestRelaxed_InvalidProtobufEntryIsSkipped(t *testing.T) {
	entries := map[string][]byte{
		efdi.DeviceDescriptionName: marshal(t, &efdi.ISO11783_TaskData{Device: []*efdi.Device{strictDevice()}}),
		"TLG00001.bin":             marshal(t, &efdi.TimeLog{Filename: "TLG00001", Time: []*efdi.Time{timeAt(0, nil)}}),
		"TLG00002.bin":             {0xFF, 0xFF, 0xFF},
	}
	data := zipOf(t, entries, efdi.DeviceDescriptionName, "TLG00001.bin", "TLG00002.bin")
	_, err := efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)))
	require.Error(t, err, "strict")

	var w efdi.Warnings
	set, err := efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)), efdi.Relaxed(&w))
	require.NoError(t, err)
	require.Len(t, set.TimeLogs, 1)
	assert.Equal(t, "TLG00001.bin", set.TimeLogs[0].Name)
	assert.NotNil(t, set.DeviceDescription)
	want := efdi.Warning{Kind: efdi.WarningSkippedEntry, File: "TLG00002.bin"}
	x := w.List()
	require.Len(t, x, 1)
	want.Err = x[0].Err
	assert.Equal(t, want, x[0])

	var ws efdi.Warnings
	stream, err := efdi.StreamTimeLogSetZip(t.Context(), bytes.NewReader(data), int64(len(data)), efdi.Relaxed(&ws))
	require.NoError(t, err)
	require.Len(t, stream.TimeLogs, 1)
	assert.Equal(t, "TLG00001.bin", stream.TimeLogs[0].Name)
	require.Len(t, ws.List(), 1)
	assert.Equal(t, efdi.WarningSkippedEntry, ws.List()[0].Kind)
	assert.Equal(t, "TLG00002.bin", ws.List()[0].File)

	entries[efdi.DeviceDescriptionName] = []byte{0xFF}
	data = zipOf(t, entries, efdi.DeviceDescriptionName, "TLG00001.bin", "TLG00002.bin")
	w = efdi.Warnings{}
	set, err = efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)), efdi.Relaxed(&w))
	require.NoError(t, err)
	assert.Nil(t, set.DeviceDescription)
	require.Len(t, w.List(), 2)
	assert.Equal(t, efdi.DeviceDescriptionName, w.List()[0].File)
}

// relaxedWrite writes a set of the device and one time log of the records
// as ISOXML in relaxed mode.
func relaxedWrite(t *testing.T, d *efdi.Device, times ...*efdi.Time) (*writtenSet, *efdi.Warnings, error) {
	t.Helper()
	set := &efdi.TimeLogSet{
		DeviceDescription: &efdi.ISO11783_TaskData{Device: []*efdi.Device{d}},
		TimeLogs:          []*efdi.TimeLogFile{{Name: "TLG00001.bin", TimeLog: &efdi.TimeLog{Filename: "TLG00001", Time: times}}},
	}
	var w efdi.Warnings
	var buf bytes.Buffer
	if err := set.Stream(efdi.Relaxed(&w)).WriteISOXMLZip(t.Context(), &buf); err != nil {
		return nil, &w, err
	}
	files := zipFiles(t, buf.Bytes())
	td, err := isoxml.UnmarshalTaskData(files["TASKDATA.XML"])
	require.NoError(t, err)
	return &writtenSet{files: files, td: td}, &w, nil
}

func TestRelaxed_DanglingDeviceElementReferenceIsSkipped(t *testing.T) {
	times := []*efdi.Time{
		timeAt(0, &efdi.Position{PositionNorth: 50}, value(1, 1, 5), value(999999, 1, 6)),
		timeAt(1, &efdi.Position{PositionNorth: 51}, value(999999, 1, 7), value(1, 1, 8)),
	}
	_, err := writeStrict(t, strictDevice(), times...)
	require.ErrorIs(t, err, efdi.ErrInvalidReference, "strict")

	got, w, err := relaxedWrite(t, strictDevice(), times...)
	require.NoError(t, err)
	h, recs := got.records(t)
	require.Len(t, h.DataLogValues, 1)
	require.Len(t, recs, 2)
	assert.Equal(t, int32(5), recs[0].Values[0].Raw)
	assert.Equal(t, int32(8), recs[1].Values[0].Raw)
	requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningSkippedReference, File: "TLG00001.bin", TimeLog: "TLG00001", Record: 1, Element: "device element 999999",
	}, efdi.ErrInvalidReference)
}

func TestRelaxed_EFDIDeviceDescriptionOutOfRange(t *testing.T) {
	d := strictDevice()
	d.DeviceLocalizationLabel = nil
	d.DeviceValuePresentation[0].Offset = 5_000_000_000
	d.DeviceProcessData = append(d.DeviceProcessData, &efdi.DeviceProcessData{DeviceProcessDataObjectId: 11, DeviceProcessDataDdi: 0x10000})
	d.DeviceElement = append(d.DeviceElement, &efdi.DeviceElement{
		DeviceElementId: &efdi.UID{Number: 3}, DeviceElementObjectId: 32, DeviceElementType: 9, ParentObjectId: 30,
	})
	d.DeviceElement[1].DeviceObjectReference = []*efdi.DeviceObjectReference{{DeviceObjectId: 11}, {DeviceObjectId: 77}}
	_, err := writeStrict(t, d)
	require.ErrorIs(t, err, efdi.ErrInvalidDeviceDescription, "strict")

	got, w, err := relaxedWrite(t, d, timeAt(0, &efdi.Position{PositionNorth: 50}, value(1, 1, 5), value(3, 1, 6)))
	require.NoError(t, err)
	dvc := got.td.Device[0]
	assert.Empty(t, dvc.DeviceLocalizationLabel)
	assert.Empty(t, dvc.DeviceValuePresentation, "the DVP out of range")
	require.Len(t, dvc.DeviceProcessData, 1, "the DPD above FFFF")
	assert.Zero(t, dvc.DeviceProcessData[0].DeviceValuePresentationObjectId, "the reference to the skipped DVP")
	require.Len(t, dvc.DeviceElement, 2, "the DET of type 9")
	assert.Empty(t, dvc.DeviceElement[1].DeviceObjectReference)
	_, recs := got.records(t)
	require.Len(t, recs, 1)
	assert.Len(t, recs[0].Values, 1, "the value of the skipped DET")

	var got2 []string
	for _, x := range w.List() {
		got2 = append(got2, x.File+": "+string(x.Kind)+" "+x.Element)
	}
	dd := efdi.DeviceDescriptionName + ": "
	assert.Equal(t, []string{
		dd + "dropped attribute device 1 G",
		dd + "skipped element device 1 object 1",
		dd + "skipped reference device 1 object 10",
		dd + "skipped element device 1 object 11",
		dd + "skipped element device 1 object 32",
		dd + "skipped reference device 1 object 31",
		dd + "skipped reference device 1 object 31",
		"TLG00001.bin: skipped reference device element 3",
	}, got2)
}

func TestRelaxed_TooManyColumnsAndWideDDIs(t *testing.T) {
	var values []*efdi.DataLogValue
	for ddi := range uint32(256) {
		values = append(values, value(1, ddi+1, int64(ddi)))
	}
	values = append(values, value(1, 0x10000, 1))
	_, err := writeStrict(t, strictDevice(), timeAt(0, &efdi.Position{}, values...))
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog, "strict")

	got, w, err := relaxedWrite(t, strictDevice(), timeAt(0, &efdi.Position{}, values...))
	require.NoError(t, err)
	h, recs := got.records(t)
	assert.Len(t, h.DataLogValues, 255)
	assert.Len(t, recs[0].Values, 255)
	list := w.List()
	require.Len(t, list, 2)
	for _, x := range list {
		assert.Equal(t, efdi.WarningSkippedValue, x.Kind)
		assert.Equal(t, 1, x.Record)
		assert.ErrorIs(t, x.Err, efdi.ErrInvalidTimeLog)
	}
	assert.Equal(t, "device element 1 DDI 0100", list[0].Element)
	assert.Equal(t, "device element 1 DDI 10000", list[1].Element)
}

func TestRelaxed_RecordsThatCannotBeWrittenAreSkipped(t *testing.T) {
	cases := map[string]*efdi.Time{
		"no start":         {PositionStart: &efdi.Position{}},
		"time before 1980": {Start: timestamppb.New(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)), PositionStart: &efdi.Position{}},
		"time beyond 65535 days": {
			Start: timestamppb.New(time.Date(2160, 1, 1, 0, 0, 0, 0, time.UTC)), PositionStart: &efdi.Position{},
		},
		"north not a number":       timeAt(5, &efdi.Position{PositionNorth: math.NaN()}),
		"east out of range":        timeAt(5, &efdi.Position{PositionEast: 300}),
		"altitude beyond 32 bits":  timeAt(5, &efdi.Position{PositionUp: math.MaxInt32 + 1}),
		"position status too big":  timeAt(5, &efdi.Position{PositionStatus: 256}),
		"position status negative": timeAt(5, &efdi.Position{PositionStatus: -1}),
	}
	for name, broken := range cases {
		t.Run(name, func(t *testing.T) {
			times := []*efdi.Time{timeAt(0, &efdi.Position{PositionNorth: 1}, value(1, 1, 1)), broken,
				timeAt(9, &efdi.Position{PositionNorth: 3}, value(1, 1, 3))}
			_, err := writeStrict(t, strictDevice(), times...)
			require.Error(t, err, "strict")

			got, w, err := relaxedWrite(t, strictDevice(), times...)
			require.NoError(t, err)
			_, recs := got.records(t)
			require.Len(t, recs, 2)
			assert.InDelta(t, 1, recs[0].Position.North, 1e-9)
			assert.InDelta(t, 3, recs[1].Position.North, 1e-9)
			requireWarning(t, w, efdi.Warning{Kind: efdi.WarningSkippedRecord, File: "TLG00001.bin", TimeLog: "TLG00001", Record: 2},
				efdi.ErrInvalidTimeLog)
		})
	}
}

func TestRelaxed_ValueBeyond32BitsIsSkipped(t *testing.T) {
	times := []*efdi.Time{timeAt(0, &efdi.Position{}, value(1, 1, math.MaxInt32+1), value(1, 2, 4))}
	_, err := writeStrict(t, strictDevice(), times...)
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog, "strict")

	got, w, err := relaxedWrite(t, strictDevice(), times...)
	require.NoError(t, err)
	h, recs := got.records(t)
	assert.Len(t, h.DataLogValues, 2, "the column stays")
	require.Len(t, recs[0].Values, 1)
	assert.Equal(t, int32(4), recs[0].Values[0].Raw)
	requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningSkippedValue, File: "TLG00001.bin", TimeLog: "TLG00001", Record: 1, Element: "device element 1 DDI 0001",
	}, efdi.ErrInvalidTimeLog)
}

func TestRelaxed_ExportSkipsRecordsThatCannotBeMoved(t *testing.T) {
	set := exportSet()
	set.TimeLogs[1].TimeLog.Time[1].Start = nil
	replace := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	opts := efdi.ExportOptions{ReplaceTime: &replace}
	_, err := set.Export(opts)
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog, "strict")

	var w efdi.Warnings
	var out bytes.Buffer
	require.NoError(t, set.Stream(efdi.Relaxed(&w)).ExportZip(t.Context(), &out, opts))
	got, err := efdi.ReadTimeLogSetZip(bytes.NewReader(out.Bytes()), int64(out.Len()))
	require.NoError(t, err)
	require.Len(t, got.TimeLogs, 2)
	first := got.TimeLogs[0].TimeLog.GetTime()
	require.Len(t, first, 2)
	assert.True(t, replace.Equal(first[0].GetStart().AsTime()))
	assert.True(t, replace.Add(2*time.Second).Equal(first[1].GetStart().AsTime()), "record 3 keeps its distance")
	assert.Len(t, got.TimeLogs[1].TimeLog.GetTime(), 3)
	requireWarning(t, &w, efdi.Warning{Kind: efdi.WarningSkippedRecord, File: "TLG00001.bin", TimeLog: "TLG00001", Record: 2},
		efdi.ErrInvalidTimeLog)

	// A moved start beyond the range of a Timestamp.
	set = exportSet()
	late := time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	opts.ReplaceTime = &late
	w = efdi.Warnings{}
	out.Reset()
	require.NoError(t, set.Stream(efdi.Relaxed(&w)).ExportZip(t.Context(), &out, opts))
	got, err = efdi.ReadTimeLogSetZip(bytes.NewReader(out.Bytes()), int64(out.Len()))
	require.NoError(t, err)
	assert.Len(t, got.TimeLogs[0].TimeLog.GetTime(), 1)
	assert.Len(t, got.TimeLogs[1].TimeLog.GetTime(), 1, "the next time log starts at the last start")
	assert.Equal(t, 4, w.Len(), "two records of each time log")
}

func TestRelaxed_NoReadableTimeLogFails(t *testing.T) {
	assertFails := func(t *testing.T, err error, w *efdi.Warnings, kind efdi.WarningKind) {
		t.Helper()
		require.ErrorIs(t, err, efdi.ErrNoReadableTimeLog)
		var we *efdi.WarningsError
		require.ErrorAs(t, err, &we)
		require.NotEmpty(t, we.Warnings)
		assert.Equal(t, w.List(), we.Warnings)
		assert.Equal(t, kind, we.Warnings[0].Kind)
		assert.Contains(t, err.Error(), we.Warnings[0].String())
	}

	t.Run("ISOXML time log files missing", func(t *testing.T) {
		fsys := unitFS(t, oneDLVHeader)
		delete(fsys, "TLG00001.BIN")
		_, w, err := relaxedFromFS(t, fsys)
		assertFails(t, err, w, efdi.WarningSkippedTimeLog)
	})
	t.Run("ISOXML records all broken", func(t *testing.T) {
		fsys := unitFS(t, oneDLVHeader)
		fsys["TLG00001.BIN"] = &fstest.MapFile{Data: fsys["TLG00001.BIN"].Data[:5]}
		_, w, err := relaxedFromFS(t, fsys)
		assertFails(t, err, w, efdi.WarningSkippedRecord)
	})
	t.Run("EFDI entries all invalid", func(t *testing.T) {
		data := zipOf(t, map[string][]byte{"TLG00001.bin": {0xFF}}, "TLG00001.bin")
		var w efdi.Warnings
		_, err := efdi.ReadTimeLogSetZip(bytes.NewReader(data), int64(len(data)), efdi.Relaxed(&w))
		assertFails(t, err, &w, efdi.WarningSkippedEntry)
		w = efdi.Warnings{}
		_, err = efdi.StreamTimeLogSetZip(t.Context(), bytes.NewReader(data), int64(len(data)), efdi.Relaxed(&w))
		assertFails(t, err, &w, efdi.WarningSkippedEntry)
	})
	t.Run("EFDI records all unwritable", func(t *testing.T) {
		_, w, err := relaxedWrite(t, strictDevice(), &efdi.Time{}, &efdi.Time{})
		assertFails(t, err, w, efdi.WarningSkippedRecord)
		assert.Equal(t, 2, w.Len())
	})
	t.Run("export records all unmovable", func(t *testing.T) {
		set := exportSet()
		for _, f := range set.TimeLogs {
			for _, tim := range f.TimeLog.GetTime() {
				tim.Start = nil
			}
		}
		replace := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
		var w efdi.Warnings
		err := set.Stream(efdi.Relaxed(&w)).ExportZip(t.Context(), &bytes.Buffer{}, efdi.ExportOptions{ReplaceTime: &replace})
		assertFails(t, err, &w, efdi.WarningSkippedRecord)
	})
	t.Run("no time logs is no error", func(t *testing.T) {
		_, w, err := relaxedFromFS(t, unitFS(t))
		require.NoError(t, err)
		assert.Zero(t, w.Len())
	})
	t.Run("an empty time log is readable", func(t *testing.T) {
		fsys := unitFS(t, oneDLVHeader)
		fsys["TLG00001.BIN"] = &fstest.MapFile{}
		_, w, err := relaxedFromFS(t, fsys)
		require.NoError(t, err)
		assert.Zero(t, w.Len())
	})
}

func TestRelaxed_WarningsAreCapped(t *testing.T) {
	var times []*efdi.Time
	for i := range 1000 {
		times = append(times, timeAt(i, &efdi.Position{}, value(1, 1, math.MaxInt64)))
	}
	times = append(times, timeAt(1000, &efdi.Position{}, value(1, 1, 1)))
	_, w, err := relaxedWrite(t, strictDevice(), times...)
	require.NoError(t, err)
	assert.Len(t, w.List(), efdi.DefaultMaxWarnings)
	assert.Equal(t, 1000-efdi.DefaultMaxWarnings, w.Dropped())
	assert.Equal(t, 1000, w.Len())
	assert.Contains(t, w.String(), "and 900 more")

	w = &efdi.Warnings{Max: 3}
	set := &efdi.TimeLogSet{
		DeviceDescription: &efdi.ISO11783_TaskData{Device: []*efdi.Device{strictDevice()}},
		TimeLogs:          []*efdi.TimeLogFile{{Name: "TLG00001.bin", TimeLog: &efdi.TimeLog{Filename: "TLG00001", Time: times[:1000]}}},
	}
	err = set.Stream(efdi.Relaxed(w)).WriteISOXMLZip(t.Context(), &bytes.Buffer{})
	require.NoError(t, err, "a record without values is still a record")
	assert.Len(t, w.List(), 3)
	assert.Equal(t, 997, w.Dropped())
}

func TestRelaxed_WithoutWarnings(t *testing.T) {
	fsys := unitFS(t, oneDLVHeader)
	delete(fsys, "TLG00001.BIN")
	set, err := isoxml.ReadTaskDataSet(fsys)
	require.NoError(t, err)
	_, err = efdi.FromTaskDataSet(set, time.UTC, efdi.Relaxed(nil))
	var we *efdi.WarningsError
	require.ErrorAs(t, err, &we)
	assert.Len(t, we.Warnings, 1, "the error lists the warnings when the caller keeps none")
	assert.True(t, errors.Is(err, efdi.ErrNoReadableTimeLog))
}

// A record whose first value index the header lacks still has the length
// its value count gives: the next record follows it.
func TestRelaxed_RecordAfterABadValueIndexIsReadWhole(t *testing.T) {
	const header = `<TIM A="" D="4"><PTN A="" B=""/><DLV A="0001" B="" C="DET1"/><DLV A="0002" B="" C="DET1"/></TIM>`
	var recs []*isoxml.TimeLogRecord
	for s := range 3 {
		tt, err := isoxml.TimeLogTimeOf(time.Date(2026, 6, 1, 12, 0, s, 0, time.UTC))
		require.NoError(t, err)
		recs = append(recs, &isoxml.TimeLogRecord{HasTime: true, Time: tt, Position: isoxml.TimeLogPosition{
			Fields: isoxml.PositionFieldNorth | isoxml.PositionFieldEast, North: 50, East: 8,
		}, Values: []isoxml.TimeLogValue{{Index: 0, DDI: 1, Raw: int32(s)}, {Index: 1, DDI: 2, Raw: 9}}})
	}
	fsys := fsWithRecords(t, header, recs...)
	fsys["TASKDATA.XML"] = &fstest.MapFile{Data: []byte(unitTaskDataWith(`<TLG A="TLG00001" C="1"/>`))}
	const size = 6 + 8 + 1 + 2*5
	bin := bytes.Clone(fsys["TLG00001.BIN"].Data)
	require.Len(t, bin, 3*size)
	bin[size+15] = 7 // the index of the first value of record 2
	fsys["TLG00001.BIN"] = &fstest.MapFile{Data: bin}

	got, w, err := relaxedFromFS(t, fsys)
	require.NoError(t, err)
	times := got.TimeLogs[0].TimeLog.GetTime()
	require.Len(t, times, 2)
	assert.Equal(t, int64(1780315202), times[1].GetStart().GetSeconds())
	assert.Equal(t, int64(2), times[1].GetDataLogValue()[0].GetProcessDataValue())
	requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningSkippedRecord, File: "TLG00001.BIN", TimeLog: "TLG00001", Record: 2,
	}, efdi.ErrInvalidTimeLog)

	// A strict conversion names the record and its offset.
	_, err = fromFS(t, fsys)
	require.ErrorIs(t, err, efdi.ErrInvalidTimeLog)
	assert.ErrorContains(t, err, "record 2 at byte 25")
}

// An empty time log does not make a set readable whose other time logs
// have records, all broken: as in the conversion to ISOXML.
func TestRelaxed_EmptyTimeLogBesideBrokenOnesIsNotReadable(t *testing.T) {
	fsys := unitFS(t, oneDLVHeader, oneDLVHeader)
	fsys["TLG00001.BIN"] = &fstest.MapFile{}
	fsys["TLG00002.BIN"] = &fstest.MapFile{Data: fsys["TLG00002.BIN"].Data[:5]}
	_, _, err := relaxedFromFS(t, fsys)
	require.ErrorIs(t, err, efdi.ErrNoReadableTimeLog)
}

// A missing device element is reported once, whatever DDIs refer to it.
func TestRelaxed_MissingDeviceElementWarnsOnce(t *testing.T) {
	_, w, err := relaxedWrite(t, strictDevice(),
		timeAt(0, &efdi.Position{}, value(1, 1, 1), value(9, 1, 1), value(9, 2, 1), value(9, 3, 1)))
	require.NoError(t, err)
	requireWarning(t, w, efdi.Warning{
		Kind: efdi.WarningSkippedReference, File: "TLG00001.bin", TimeLog: "TLG00001", Record: 1, Element: "device element 9",
	}, efdi.ErrInvalidReference)
}

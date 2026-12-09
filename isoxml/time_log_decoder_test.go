package isoxml_test

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

const fullHeader = `<TIM A="" D="4"><PTN A="" B="" C="" D="" E="" F="" G="" H="" I=""/>` +
	`<DLV A="0043" B="" C="DET-1"/><DLV A="0001" B="" C="DET-1"/></TIM>`

func mustHeader(t testing.TB, xml string) *isoxml.TimeLogHeader {
	t.Helper()
	h, err := isoxml.ParseTimeLogHeader(strings.NewReader(xml))
	require.NoError(t, err)
	return h
}

func TestParseTimeLogHeader_PresenceDefinesLayout(t *testing.T) {
	h := mustHeader(t, `<?xml version="1.0" encoding="ISO-8859-1"?>
		<TIM A="" D="4"><PTN A="" B="" C="98765" D="4" E="" G="11" X="ignored"/><DLV A="E001" B="" C="DET-1"/></TIM>`)
	assert.Equal(t, isoxml.TimeTypeEffective, h.Type)
	assert.Equal(t, isoxml.PositionFieldNorth|isoxml.PositionFieldEast|isoxml.PositionFieldPDOP, h.Logged)
	assert.Equal(t, isoxml.TimeLogPosition{
		Fields:     isoxml.PositionFieldUp | isoxml.PositionFieldStatus | isoxml.PositionFieldSatellites,
		Up:         98765,
		Status:     4,
		Satellites: 11,
	}, h.Fixed)
	assert.Equal(t, []uint16{0xE001}, h.DDIs)
	require.Len(t, h.DataLogValues, 1)
	assert.Equal(t, "DET-1", h.DataLogValues[0].DeviceElementIdRef)
}

func TestParseTimeLogHeader_FixedValues(t *testing.T) {
	h := mustHeader(t, `<TIM A="" D="4"><PTN A="52.5" B="-13.25" E="1.5" F="0.7" H="1000" I="16950"/></TIM>`)
	assert.Equal(t, isoxml.PositionField(0), h.Logged)
	assert.Equal(t, isoxml.TimeLogPosition{
		Fields: isoxml.PositionFieldNorth | isoxml.PositionFieldEast | isoxml.PositionFieldPDOP |
			isoxml.PositionFieldHDOP | isoxml.PositionFieldGPSUTCTime | isoxml.PositionFieldGPSUTCDate,
		North: 52.5, East: -13.25, PDOP: 1.5, HDOP: 0.7, GPSUTCTime: 1000, GPSUTCDate: 16950,
	}, h.Fixed)
}

func TestParseTimeLogHeader_WithoutPosition(t *testing.T) {
	h := mustHeader(t, `<TIM A="" D="4"><DLV A="0043" B="" C="DET-1"/></TIM>`)
	assert.Zero(t, h.Logged)
	assert.Zero(t, h.Fixed.Fields)

	data := tlgBytes(nil).time(1, 2).values([2]int32{0, 7})
	rec, err := isoxml.NewTimeLogDecoder(h, bytes.NewReader(data)).Next()
	require.NoError(t, err)
	assert.Equal(t, []isoxml.TimeLogValue{{Index: 0, DDI: 0x43, Raw: 7}}, rec.Values)
}

func TestParseTimeLogHeader_Errors(t *testing.T) {
	for name, xml := range map[string]string{
		"not a TIM":                `<TLG A="TLG00001"/>`,
		"truncated":                `<TIM A="" D="4"><PTN A=""`,
		"bad DDI":                  `<TIM A="" D="4"><DLV A="XYZ" B="" C="DET-1"/></TIM>`,
		"DDI too long":             `<TIM A="" D="4"><DLV A="10043" B="" C="DET-1"/></TIM>`,
		"logged unknown attribute": `<TIM A="" D="4"><PTN A="" Z=""/></TIM>`,
		"bad fixed value":          `<TIM A="" D="4"><PTN A="" D="north"/></TIM>`,
		"fixed value out of range": `<TIM A="" D="4"><PTN G="256"/></TIM>`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := isoxml.ParseTimeLogHeader(strings.NewReader(xml))
			assert.ErrorIs(t, err, isoxml.ErrInvalidTimeLogHeader)
		})
	}
}

func TestTimeLogDecoder_EmptyBinary(t *testing.T) {
	dec := isoxml.NewTimeLogDecoder(mustHeader(t, fullHeader), bytes.NewReader(nil))
	_, err := dec.Next()
	assert.ErrorIs(t, err, io.EOF)
	_, err = dec.Next()
	assert.ErrorIs(t, err, io.EOF)
	assert.NoError(t, dec.Close())
}

// requireRecordError asserts that err is the *TimeLogRecordError for the
// record and offset with the issue.
func requireRecordError(t *testing.T, err error, record int, offset int64, issue isoxml.TimeLogIssue) {
	t.Helper()
	require.ErrorIs(t, err, isoxml.ErrInvalidTimeLogRecord)
	var recErr *isoxml.TimeLogRecordError
	require.ErrorAs(t, err, &recErr)
	assert.Equal(t, isoxml.TimeLogRecordError{Record: record, Offset: offset, Issue: issue}, *recErr)
}

func TestTimeLogDecoder_TruncatedRecord(t *testing.T) {
	h := mustHeader(t, fullHeader)
	dec := isoxml.NewTimeLogDecoder(h, bytes.NewReader([]byte{1, 2, 3}))
	_, err := dec.Next()
	requireRecordError(t, err, 1, 0, isoxml.TimeLogIssueTruncated)
	assert.EqualError(t, err, "invalid time log record: record 1 at byte 0: truncated record")
	_, err = dec.Next()
	require.ErrorIs(t, err, io.EOF)

	// Bytes after the last record that do not make a whole record.
	data := tlgBytes(nil).time(10, 0).fullPosition(1, 2).values()
	first := int64(len(data))
	data = append(data, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF)
	dec = isoxml.NewTimeLogDecoder(h, bytes.NewReader(data))
	rec, err := dec.Next()
	require.NoError(t, err)
	assert.Equal(t, isoxml.TimeLogTime{Days: 10}, rec.Time)
	_, err = dec.Next()
	requireRecordError(t, err, 2, first, isoxml.TimeLogIssueTruncated)
	_, err = dec.Next()
	require.ErrorIs(t, err, io.EOF)
}

func TestTimeLogDecoder_ValueIndexTheHeaderLacks(t *testing.T) {
	h := mustHeader(t, `<TIM A="" D="4"><DLV A="0043" B="" C="DET-1"/></TIM>`)
	data := tlgBytes(nil).time(10, 1000).values([2]int32{0, 1})
	second := int64(len(data))
	data = data.time(10, 2000).values([2]int32{0, 2}, [2]int32{1, 3}, [2]int32{0, 4})
	third := int64(len(data))
	data = data.time(10, 3000).values([2]int32{0, 5})

	dec := isoxml.NewTimeLogDecoder(h, bytes.NewReader(data))
	rec, err := dec.Next()
	require.NoError(t, err)
	assert.Equal(t, int64(0), rec.Offset)
	_, err = dec.Next()
	requireRecordError(t, err, 2, second, isoxml.TimeLogIssueValueIndex)
	// The broken record is read to the end its value count gives.
	rec, err = dec.Next()
	require.NoError(t, err)
	assert.Equal(t, third, rec.Offset)
	assert.Equal(t, isoxml.TimeLogTime{Days: 10, Milliseconds: 3000}, rec.Time)
	assert.Equal(t, []isoxml.TimeLogValue{{Index: 0, DDI: 0x43, Raw: 5}}, rec.Values)
	_, err = dec.Next()
	require.ErrorIs(t, err, io.EOF)

	// When the file ends inside the rest of the record, the decoding ends.
	data = tlgBytes(nil).time(10, 1000).values([2]int32{1, 1}, [2]int32{0, 2})
	dec = isoxml.NewTimeLogDecoder(h, bytes.NewReader(data[:len(data)-2]))
	_, err = dec.Next()
	requireRecordError(t, err, 1, 0, isoxml.TimeLogIssueValueIndex)
	_, err = dec.Next()
	require.ErrorIs(t, err, io.EOF)
}

func TestTimeLogDecoder_RecordsStopsAtABrokenRecord(t *testing.T) {
	h := mustHeader(t, `<TIM A="" D="4"/>`)
	data := tlgBytes(nil).time(1, 1).values().time(1, 2).values([2]int32{0, 1}).time(1, 3).values()
	var got []int32
	var gotErr error
	for rec, err := range isoxml.NewTimeLogDecoder(h, bytes.NewReader(data)).Records() {
		if err != nil {
			gotErr = err
			continue
		}
		got = append(got, rec.Time.Milliseconds)
	}
	assert.Equal(t, []int32{1}, got)
	requireRecordError(t, gotErr, 2, 7, isoxml.TimeLogIssueValueIndex)
}

func TestTimeLogDecoder_Offsets(t *testing.T) {
	h := mustHeader(t, `<TIM A="" D="4"><DLV A="0043" B="" C="DET-1"/></TIM>`)
	data := tlgBytes(nil).time(10, 1000).values([2]int32{0, 1})
	first := len(data)
	data = data.time(10, 2000).values()

	dec := isoxml.NewTimeLogDecoder(h, bytes.NewReader(data))
	rec, err := dec.Next()
	require.NoError(t, err)
	assert.Equal(t, int64(0), rec.Offset)
	rec, err = dec.Next()
	require.NoError(t, err)
	assert.Equal(t, int64(first), rec.Offset)
	assert.Equal(t, isoxml.TimeLogTime{Days: 10, Milliseconds: 2000}, rec.Time)
	_, err = dec.Next()
	assert.ErrorIs(t, err, io.EOF)
}

func TestTimeLogDecoder_RecordsStopsEarly(t *testing.T) {
	h := mustHeader(t, `<TIM A="" D="4"/>`)
	data := tlgBytes(nil).time(1, 1).values().time(1, 2).values().time(1, 3).values()
	dec := isoxml.NewTimeLogDecoder(h, bytes.NewReader(data))
	for _, err := range dec.Records() {
		require.NoError(t, err)
		break
	}
	rec, err := dec.Next()
	require.NoError(t, err)
	assert.Equal(t, int32(2), rec.Time.Milliseconds)
}

var errBroken = errors.New("broken disk")

type failingReader struct{ data []byte }

func (r *failingReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, errBroken
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func TestTimeLogDecoder_ReaderErrors(t *testing.T) {
	h := mustHeader(t, fullHeader)
	record := tlgBytes(nil).time(1, 1).fullPosition(1, 2).values([2]int32{0, 1})
	for _, cut := range []int{0, 3, 10, len(record) - 2, len(record)} {
		dec := isoxml.NewTimeLogDecoder(h, &failingReader{data: record[:cut]})
		var gotErr error
		for _, err := range dec.Records() {
			gotErr = err
		}
		require.ErrorIs(t, gotErr, errBroken, "cut %d", cut)
		assert.ErrorIs(t, gotErr, isoxml.ErrReadingTimeLog)
		_, err := dec.Next()
		assert.ErrorIs(t, err, io.EOF, "cut %d", cut)
	}
}

func TestTimeLogTime_Time(t *testing.T) {
	tt := isoxml.TimeLogTime{Days: 16950, Milliseconds: 28_800_500}
	got, err := tt.Time(time.UTC)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, time.May, 29, 8, 0, 0, 500_000_000, time.UTC), got)

	berlin, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	at := func(year int, month time.Month, day, hour, minute int) isoxml.TimeLogTime {
		wall := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
		days := wall.Sub(time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)) / (24 * time.Hour)
		ms := wall.Sub(time.Date(year, month, day, 0, 0, 0, 0, time.UTC)).Milliseconds()
		return isoxml.TimeLogTime{Days: uint16(days), Milliseconds: int32(ms)}
	}
	for name, tc := range map[string]struct {
		in   isoxml.TimeLogTime
		want time.Time
	}{
		"summer":                    {at(2026, time.July, 1, 12, 0), time.Date(2026, time.July, 1, 10, 0, 0, 0, time.UTC)},
		"winter":                    {at(2026, time.January, 1, 12, 0), time.Date(2026, time.January, 1, 11, 0, 0, 0, time.UTC)},
		"overlap takes the earlier": {at(2026, time.October, 25, 2, 30), time.Date(2026, time.October, 25, 0, 30, 0, 0, time.UTC)},
		"after the overlap":         {at(2026, time.October, 25, 3, 30), time.Date(2026, time.October, 25, 2, 30, 0, 0, time.UTC)},
		"gap moves forward":         {at(2026, time.March, 29, 2, 30), time.Date(2026, time.March, 29, 1, 30, 0, 0, time.UTC)},
		"after the gap":             {at(2026, time.March, 29, 3, 30), time.Date(2026, time.March, 29, 1, 30, 0, 0, time.UTC)},
		"before the gap":            {at(2026, time.March, 29, 1, 30), time.Date(2026, time.March, 29, 0, 30, 0, 0, time.UTC)},
	} {
		got, err := tc.in.Time(berlin)
		require.NoError(t, err, name)
		assert.True(t, tc.want.Equal(got), "%s: want %s, got %s", name, tc.want, got)
	}

	_, err = tt.Time(nil)
	assert.ErrorIs(t, err, isoxml.ErrNoTimezone)
}

func TestTaskDataSet_OpenTimeLogErrors(t *testing.T) {
	fsys := fstest.MapFS{
		"TASKDATA.XML": {Data: []byte(`<ISO11783_TaskData VersionMajor="4"><TSK A="TSK1" G="4">` +
			`<TLG A="TLG00001" C="1"/><TLG A="TLG00002" C="1"/><TLG A="TLG00003" C="1"/>` +
			`<GRD A="0" B="0" C="1" D="1" E="1" F="1" G="GRD00001" I="2"/></TSK></ISO11783_TaskData>`)},
		"TLG00001.BIN": {Data: []byte{}},
		"TLG00002.XML": {Data: []byte(fullHeader)},
		"TLG00003.XML": {Data: []byte(`<TIM A="" D="4"><DLV A="nope" B="" C="DET-1"/></TIM>`)},
		"TLG00003.BIN": {Data: []byte{}},
	}
	set, err := isoxml.ReadTaskDataSet(fsys)
	require.NoError(t, err)
	refs := set.BinaryFiles()
	require.Len(t, refs, 4)

	_, err = set.OpenTimeLog(&refs[0])
	require.ErrorIs(t, err, isoxml.ErrMissingFile)
	assert.ErrorContains(t, err, "TLG00001.XML")
	_, err = set.OpenTimeLog(&refs[1])
	require.ErrorIs(t, err, isoxml.ErrMissingFile)
	assert.ErrorContains(t, err, "TLG00002.BIN")
	_, err = set.OpenTimeLog(&refs[2])
	require.ErrorIs(t, err, isoxml.ErrInvalidTimeLogHeader)
	_, err = set.OpenTimeLog(&refs[3])
	assert.ErrorIs(t, err, isoxml.ErrNotTimeLog)
}

func TestTaskDataSet_OpenTimeLogCountsHeaderAgainstLimit(t *testing.T) {
	dir := filepath.Join(fixtureRoot, "kverneland-imt-timelog")
	set, err := isoxml.ReadTaskDataSetDir(dir, isoxml.WithMaxXMLBytes(173258+100))
	require.NoError(t, err)
	_, err = set.OpenTimeLog(&set.BinaryFiles()[0])
	assert.ErrorIs(t, err, isoxml.ErrSetTooLarge)
}

// syntheticTimeLog streams n records of a header with every position field
// and two values, without holding them in memory.
type syntheticTimeLog struct {
	remaining int
	ms        int32
	pending   []byte
	size      int64
}

func (s *syntheticTimeLog) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(s.pending) == 0 {
			if s.remaining == 0 {
				break
			}
			s.remaining--
			s.ms += 100
			s.pending = tlgBytes(s.pending[:0]).time(16950, s.ms).fullPosition(s.ms, -s.ms).
				values([2]int32{0, s.ms}, [2]int32{1, -s.ms})
		}
		c := copy(p[n:], s.pending)
		s.pending = s.pending[c:]
		n += c
	}
	s.size += int64(n)
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

// TestTimeLogDecoder_BoundedHeap decodes a time log far larger than the
// heap it is allowed, generated on the fly so the file is never in memory.
func TestTimeLogDecoder_BoundedHeap(t *testing.T) {
	const records = 1_200_000 // 41 bytes each: about 49 MB
	const maxHeapGrowth = 8 << 20
	// Measure the heap with the default collector setting, whatever GOGC says.
	defer debug.SetGCPercent(debug.SetGCPercent(100))
	src := &syntheticTimeLog{remaining: records}
	dec := isoxml.NewTimeLogDecoder(mustHeader(t, fullHeader), src)

	var m runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&m)
	base := m.HeapAlloc
	var peak uint64
	count := 0
	for rec, err := range dec.Records() {
		require.NoError(t, err)
		if len(rec.Values) != 2 {
			t.Fatalf("record %d: %d values", count, len(rec.Values))
		}
		count++
		if count%50_000 == 0 {
			runtime.ReadMemStats(&m)
			peak = max(peak, m.HeapAlloc)
		}
	}
	assert.Equal(t, records, count)
	assert.Greater(t, src.size, int64(40<<20))
	assert.Less(t, peak-min(peak, base), uint64(maxHeapGrowth),
		"heap grew by %d bytes while decoding %d bytes", peak-min(peak, base), src.size)
}

func FuzzTimeLogDecoder(f *testing.F) {
	f.Add(syntheticTimeLog1())
	f.Add(syntheticTimeLog2())
	f.Add([]byte{})
	h := mustHeader(f, fullHeader)
	f.Fuzz(func(t *testing.T, data []byte) {
		// Strict, going on after each broken record, and relaxed give the
		// same records.
		var strict []*isoxml.TimeLogRecord
		dec := isoxml.NewTimeLogDecoder(h, bytes.NewReader(data))
		broken := 0
		for n := 0; ; n++ {
			require.LessOrEqual(t, n, len(data))
			rec, err := dec.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			var recErr *isoxml.TimeLogRecordError
			if errors.As(err, &recErr) {
				broken++
				require.LessOrEqual(t, recErr.Offset, int64(len(data)))
				continue
			}
			require.NoError(t, err)
			require.LessOrEqual(t, rec.Offset, int64(len(data)))
			for _, v := range rec.Values {
				require.Less(t, v.Index, len(h.DDIs))
			}
			strict = append(strict, rec)
		}
		var w isoxml.Warnings
		var relaxed []*isoxml.TimeLogRecord
		for rec, err := range isoxml.NewTimeLogDecoder(h, bytes.NewReader(data), isoxml.Relaxed(&w)).Records() {
			require.NoError(t, err)
			relaxed = append(relaxed, rec)
		}
		require.Equal(t, strict, relaxed)
		require.Equal(t, broken, w.Len())
	})
}

package isoxml_test

import (
	"bytes"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

func decodeAll(t *testing.T, header *isoxml.TimeLogHeader, data []byte) []*isoxml.TimeLogRecord {
	t.Helper()
	var records []*isoxml.TimeLogRecord
	for rec, err := range isoxml.NewTimeLogDecoder(header, bytes.NewReader(data)).Records() {
		require.NoError(t, err)
		records = append(records, rec)
	}
	return records
}

func encodeAll(t *testing.T, header *isoxml.TimeLogHeader, records []*isoxml.TimeLogRecord) []byte {
	t.Helper()
	var buf bytes.Buffer
	enc := isoxml.NewTimeLogEncoder(header, &buf)
	for _, rec := range records {
		require.NoError(t, enc.Encode(rec))
	}
	require.NoError(t, enc.Flush())
	assert.Equal(t, int64(buf.Len()), enc.Written())
	return buf.Bytes()
}

func readHeader(t *testing.T, dir, name string) *isoxml.TimeLogHeader {
	t.Helper()
	data, err := os.ReadFile(findFile(t, filepath.Join(fixtureRoot, dir), name+".XML"))
	require.NoError(t, err)
	header, err := isoxml.ParseTimeLogHeader(bytes.NewReader(data))
	require.NoError(t, err)
	return header
}

// TestTimeLogEncoder_RewritesKvernelandByteForByte decodes the real time
// log and encodes its records again: the file is the same, and so are the
// records decoded from it.
func TestTimeLogEncoder_RewritesKvernelandByteForByte(t *testing.T) {
	header := readHeader(t, "kverneland-imt-timelog", "TLG00001")
	original, err := os.ReadFile(filepath.Join(fixtureRoot, "kverneland-imt-timelog", "TLG00001.BIN"))
	require.NoError(t, err)
	records := decodeAll(t, header, original)
	require.Len(t, records, 373)

	written := encodeAll(t, header, records)
	assert.Equal(t, original, written)
	assert.Equal(t, records, decodeAll(t, header, written))
}

// TestTimeLogEncoder_SyntheticRecordsDecodeBack writes the records read
// from the damaged synthetic time logs. The damage is not written back:
// the stray bytes and the undeclared value index are gone and the cut-off
// record is left out, so those records decode without their issue. Every
// other record, including those with a repeated or earlier time, decodes
// to the record read.
func TestTimeLogEncoder_SyntheticRecordsDecodeBack(t *testing.T) {
	for _, name := range []string{"TLG00001", "TLG00002"} {
		header := readHeader(t, "synthetic-timelog", name)
		original, err := os.ReadFile(filepath.Join(fixtureRoot, "synthetic-timelog", name+".BIN"))
		require.NoError(t, err)
		var records []*isoxml.TimeLogRecord
		for _, rec := range decodeAll(t, header, original) {
			if rec.Issue != isoxml.TimeLogIssueTruncated {
				records = append(records, rec)
			}
		}
		got := decodeAll(t, header, encodeAll(t, header, records))
		require.Len(t, got, len(records), name)
		for i, want := range records {
			assert.Equal(t, want.Time, got[i].Time, "%s record %d", name, i)
			assert.Equal(t, want.Position, got[i].Position, "%s record %d", name, i)
			assert.Equal(t, want.Values, got[i].Values, "%s record %d", name, i)
			switch want.Issue {
			case isoxml.TimeLogIssueSkippedBytes, isoxml.TimeLogIssueValueIndex:
				assert.Empty(t, got[i].Issue, "%s record %d", name, i)
			default:
				assert.Equal(t, want.Issue, got[i].Issue, "%s record %d", name, i)
			}
		}
	}
}

// everyFieldHeader logs every position field and declares three values.
func everyFieldHeader() *isoxml.TimeLogHeader {
	all := isoxml.PositionFieldNorth | isoxml.PositionFieldEast | isoxml.PositionFieldUp | isoxml.PositionFieldStatus |
		isoxml.PositionFieldPDOP | isoxml.PositionFieldHDOP | isoxml.PositionFieldSatellites |
		isoxml.PositionFieldGPSUTCTime | isoxml.PositionFieldGPSUTCDate
	return &isoxml.TimeLogHeader{Type: isoxml.TimeTypeEffective, Logged: all,
		DataLogValues: []*isoxml.DataLogValue{
			{ProcessDataDDI: "0043", DeviceElementIdRef: "DET1"},
			{ProcessDataDDI: "0001", DeviceElementIdRef: "DET1"},
			{ProcessDataDDI: "E001", DeviceElementIdRef: "DET2"},
		}, DDIs: []uint16{0x43, 0x01, 0xE001}}
}

// TestTimeLogEncoder_RandomRecordsDecodeBack writes generated records with
// every position field at random values, including the extremes, and
// decodes them back.
func TestTimeLogEncoder_RandomRecordsDecodeBack(t *testing.T) {
	header := everyFieldHeader()
	r := rand.New(rand.NewPCG(23, 2026))
	records := make([]*isoxml.TimeLogRecord, 0, 5000)
	tm := isoxml.TimeLogTime{Days: 16950, Milliseconds: 0}
	for i := range 5000 {
		tm.Milliseconds += int32(r.IntN(2000)) + 1
		north := int32(r.Int64N(1_800_000_001)) - 900_000_000
		east := int32(r.Int64N(3_600_000_001)) - 1_800_000_000
		pdop, hdop := int16(r.IntN(65536)-32768), int16(r.IntN(65536)-32768)
		if i == 0 {
			north, east, pdop, hdop = math.MaxInt32, math.MinInt32, math.MaxInt16, math.MinInt16
		}
		rec := &isoxml.TimeLogRecord{HasTime: true, Time: tm, Position: isoxml.TimeLogPosition{
			Fields: header.Logged,
			North:  float64(north) * 1e-7, East: float64(east) * 1e-7,
			Up: r.Int32() - math.MaxInt32/2, Status: uint8(r.IntN(256)),
			PDOP: float32(pdop) * 0.1, HDOP: float32(hdop) * 0.1,
			Satellites: uint8(r.IntN(256)), GPSUTCTime: r.Uint32(), GPSUTCDate: uint16(r.IntN(65536)),
		}}
		for range r.IntN(5) {
			index := r.IntN(3)
			rec.Values = append(rec.Values, isoxml.TimeLogValue{Index: index, DDI: header.DDIs[index], Raw: r.Int32() - math.MaxInt32/2})
		}
		records = append(records, rec)
	}
	got := decodeAll(t, header, encodeAll(t, header, records))
	require.Len(t, got, len(records))
	for i := range records {
		got[i].Offset = 0
	}
	assert.Equal(t, records, got)
}

func TestTimeLogEncoder_FixedValuesAreNotStored(t *testing.T) {
	header := readHeader(t, "synthetic-timelog", "TLG00002")
	rec := &isoxml.TimeLogRecord{HasTime: true, Time: isoxml.TimeLogTime{Days: 1, Milliseconds: 2},
		Position: isoxml.TimeLogPosition{North: 52.1, East: 8.2, PDOP: 1.2, Up: 5, Status: 9}}
	written := encodeAll(t, header, []*isoxml.TimeLogRecord{rec})
	assert.Len(t, written, 6+4+4+2+1, "time, north, east, PDOP and the value count")
	got := decodeAll(t, header, written)[0]
	assert.Equal(t, int32(98765), got.Position.Up, "fixed in the header, not the record's")
	assert.InDelta(t, 52.1, got.Position.North, 1e-9)
}

func TestTimeLogEncoder_Errors(t *testing.T) {
	header := everyFieldHeader()
	valid := func() *isoxml.TimeLogRecord {
		return &isoxml.TimeLogRecord{HasTime: true}
	}
	tooMany := valid()
	for range 256 {
		tooMany.Values = append(tooMany.Values, isoxml.TimeLogValue{})
	}
	cases := map[string]*isoxml.TimeLogRecord{
		"no time":          {},
		"256 values":       tooMany,
		"undeclared index": {HasTime: true, Values: []isoxml.TimeLogValue{{Index: 3}}},
		"negative index":   {HasTime: true, Values: []isoxml.TimeLogValue{{Index: -1}}},
		"north":            {HasTime: true, Position: isoxml.TimeLogPosition{North: 215}},
		"east":             {HasTime: true, Position: isoxml.TimeLogPosition{East: math.NaN()}},
		"PDOP":             {HasTime: true, Position: isoxml.TimeLogPosition{PDOP: 3277}},
	}
	for name, rec := range cases {
		enc := isoxml.NewTimeLogEncoder(header, io.Discard)
		require.ErrorIs(t, enc.Encode(rec), isoxml.ErrInvalidTimeLogRecord, name)
		require.NoError(t, enc.Encode(valid()), "%s: a rejected record does not stop the encoder", name)
	}

	enc := isoxml.NewTimeLogEncoder(header, failingWriter{})
	require.NoError(t, enc.Encode(valid()), "buffered")
	require.ErrorIs(t, enc.Flush(), isoxml.ErrWritingFile)
	require.ErrorIs(t, enc.Encode(valid()), isoxml.ErrWritingFile, "the write error sticks")
	require.ErrorIs(t, enc.Close(), isoxml.ErrWritingFile)
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestMarshalTimeLogHeader(t *testing.T) {
	header := &isoxml.TimeLogHeader{
		Logged: isoxml.PositionFieldNorth | isoxml.PositionFieldEast | isoxml.PositionFieldUp,
		Fixed: isoxml.TimeLogPosition{Fields: isoxml.PositionFieldStatus | isoxml.PositionFieldPDOP,
			Status: 4, PDOP: 1.5},
		DataLogValues: []*isoxml.DataLogValue{{DeviceElementIdRef: "DET1"}, {ProcessDataDDI: "0001", DeviceElementIdRef: "DET2"}},
		DDIs:          []uint16{0xE001},
	}
	data, err := isoxml.MarshalTimeLogHeader(header)
	require.NoError(t, err)
	assert.Equal(t, `<?xml version="1.0" encoding="UTF-8"?>
<TIM A="" D="4">
  <PTN A="" B="" C="" D="4" E="1.5"></PTN>
  <DLV A="E001" B="" C="DET1"></DLV>
  <DLV A="0001" B="" C="DET2"></DLV>
</TIM>
`, string(data))
	back, err := isoxml.ParseTimeLogHeader(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, header.Logged, back.Logged)
	assert.Equal(t, header.Fixed, back.Fixed)
	assert.Equal(t, []uint16{0xE001, 0x0001}, back.DDIs)

	data, err = isoxml.MarshalTimeLogHeader(&isoxml.TimeLogHeader{Type: isoxml.TimeTypeRepair})
	require.NoError(t, err)
	assert.Contains(t, string(data), `<TIM A="" D="6"></TIM>`, "no PTN without position values")

	tooMany := &isoxml.TimeLogHeader{}
	for range 256 {
		tooMany.DataLogValues = append(tooMany.DataLogValues, &isoxml.DataLogValue{ProcessDataDDI: "0001"})
	}
	_, err = isoxml.MarshalTimeLogHeader(tooMany)
	require.ErrorIs(t, err, isoxml.ErrInvalidTimeLogHeader)
	_, err = isoxml.MarshalTimeLogHeader(&isoxml.TimeLogHeader{DataLogValues: []*isoxml.DataLogValue{nil}})
	require.ErrorIs(t, err, isoxml.ErrInvalidTimeLogHeader)
}

func TestTimeLogTimeOf(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	instant := time.Date(2026, time.June, 1, 6, 30, 15, 250_000_000, time.UTC)
	cases := []struct {
		at   time.Time
		want isoxml.TimeLogTime
	}{
		{time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC), isoxml.TimeLogTime{}},
		{instant, isoxml.TimeLogTime{Days: 16953, Milliseconds: 23_415_250}},
		{instant.In(berlin), isoxml.TimeLogTime{Days: 16953, Milliseconds: 30_615_250}},
		{time.Date(2159, time.June, 6, 23, 59, 59, 999_000_000, time.UTC), isoxml.TimeLogTime{Days: 65535, Milliseconds: 86_399_999}},
	}
	for _, c := range cases {
		got, err := isoxml.TimeLogTimeOf(c.at)
		require.NoError(t, err, c.at)
		assert.Equal(t, c.want, got, c.at)
		back, err := got.Time(c.at.Location())
		require.NoError(t, err)
		assert.True(t, back.Equal(c.at.Truncate(time.Millisecond)), "%s: %s", c.at, back)
	}
	for _, at := range []time.Time{
		time.Date(1979, time.December, 31, 23, 59, 59, 0, time.UTC),
		time.Date(2159, time.June, 7, 0, 0, 0, 0, time.UTC),
	} {
		_, err := isoxml.TimeLogTimeOf(at)
		require.ErrorIs(t, err, isoxml.ErrTimeOutOfRange, at)
	}
}

// TestTruncateTimeLogDegrees checks the coordinates IO-Tool's Java writer
// stored for the synthetic EFDI set: EfdiToIsoxmlGolden.java gives the EFDI
// positions, and the fixture holds what Java wrote for them.
func TestTruncateTimeLogDegrees(t *testing.T) {
	header := readHeader(t, "synthetic-efdi-to-isoxml", "TLG00001")
	data, err := os.ReadFile(filepath.Join(fixtureRoot, "synthetic-efdi-to-isoxml", "TLG00001.bin"))
	require.NoError(t, err)
	records := decodeAll(t, header, data)
	efdi := [][2]float64{
		{52.123456789, 8.987654321}, {52.1234571, 8.9876549}, {-0.00000001, -0.00000019}, {52.12346, 8.98766}, {52.12347, 8.98767},
	}
	require.Len(t, records, len(efdi))
	for i, p := range efdi {
		north, east := isoxml.TruncateTimeLogDegrees(p[0]), isoxml.TruncateTimeLogDegrees(p[1])
		assert.Equal(t, records[i].Position.North, north, "record %d", i)
		assert.Equal(t, records[i].Position.East, east, "record %d", i)
		rec := *records[i]
		rec.Position.North, rec.Position.East = north, east
		start := records[i].Offset
		end := int64(len(data))
		if i+1 < len(records) {
			end = records[i+1].Offset
		}
		assert.Equal(t, data[start:end], encodeAll(t, header, []*isoxml.TimeLogRecord{&rec}), "record %d", i)
	}
	assert.NotEqual(t, isoxml.TruncateTimeLogDegrees(52.123456789), math.Round(52.123456789*1e7)*1e-7, "Java truncates, rounding differs")
}

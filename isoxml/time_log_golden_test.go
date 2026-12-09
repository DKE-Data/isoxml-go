package isoxml_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // the golden files use Europe/Berlin

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// goldenRoot holds the records IO-Tool's Java decoder produces for the TLG
// fixtures; see testdata/golden/timelog/README.md.
const goldenRoot = "../testdata/golden/timelog"

type goldenFile struct {
	Fixture  string          `json:"fixture"`
	Zone     string          `json:"zone"`
	TimeLogs []goldenTimeLog `json:"timeLogs"`
}

type goldenTimeLog struct {
	Name    string         `json:"name"`
	Columns []goldenColumn `json:"columns"`
	Records []goldenRecord `json:"records"`
}

type goldenColumn struct {
	DLV        int     `json:"dlv"`
	DDI        uint16  `json:"ddi"`
	Designator string  `json:"designator"`
	Unit       string  `json:"unit"`
	Scale      float64 `json:"scale"`
	Offset     int64   `json:"offset"`
	Decimals   uint8   `json:"decimals"`
}

type goldenRecord struct {
	Days     *uint16          `json:"days"`
	MS       int32            `json:"ms"`
	UTC      string           `json:"utc"`
	Local    string           `json:"local"`
	Issue    string           `json:"issue"`
	Position goldenPosition   `json:"position"`
	Values   [][3]json.Number `json:"values"`
}

type goldenPosition struct {
	North      *float64 `json:"north,omitempty"`
	East       *float64 `json:"east,omitempty"`
	Up         *int32   `json:"up,omitempty"`
	Status     *uint8   `json:"status,omitempty"`
	PDOP       *float32 `json:"pdop,omitempty"`
	HDOP       *float32 `json:"hdop,omitempty"`
	Satellites *uint8   `json:"satellites,omitempty"`
	GPSUTCTime *uint32  `json:"gpsUtcTime,omitempty"`
	GPSUTCDate *uint16  `json:"gpsUtcDate,omitempty"`
}

// goldenValue is one value of a record as the golden files list it: the DLV
// index, the raw value and the scaled value.
type goldenValue struct {
	DLV    int
	Raw    int32
	Scaled float64
}

func loadGolden(t *testing.T, fixture string) goldenFile {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(goldenRoot, fixture+".json"))
	require.NoError(t, err)
	var g goldenFile
	require.NoError(t, json.Unmarshal(data, &g))
	require.Equal(t, fixture, g.Fixture)
	return g
}

// javaDamaged reports whether IO-Tool's Java decoder found a record
// damaged: after stray bytes it had skipped ("Invalid entry found"), with a
// value index the header lacks, or cut off. The Go decoder reads records by
// their layout and does not skip bytes, so from the first such record on
// the two read different records. The Java errors for a record with the
// same or an earlier time than the previous one describe valid records.
func javaDamaged(t *testing.T, s string) bool {
	t.Helper()
	switch {
	case s == "", s == "Same timestamp as before", strings.HasSuffix(s, "ms earlier timestamp than before"):
		return false
	case s == "Invalid entry found", s == "Input data invalid", s == "Input data incomplete":
		return true
	}
	t.Fatalf("unknown Java record error %q", s)
	return false
}

func positionOf(p isoxml.TimeLogPosition) goldenPosition {
	var g goldenPosition
	set := func(f isoxml.PositionField) bool { return p.Fields.Has(f) }
	if set(isoxml.PositionFieldNorth) {
		g.North = &p.North
	}
	if set(isoxml.PositionFieldEast) {
		g.East = &p.East
	}
	if set(isoxml.PositionFieldUp) {
		g.Up = &p.Up
	}
	if set(isoxml.PositionFieldStatus) {
		g.Status = &p.Status
	}
	if set(isoxml.PositionFieldPDOP) {
		g.PDOP = &p.PDOP
	}
	if set(isoxml.PositionFieldHDOP) {
		g.HDOP = &p.HDOP
	}
	if set(isoxml.PositionFieldSatellites) {
		g.Satellites = &p.Satellites
	}
	if set(isoxml.PositionFieldGPSUTCTime) {
		g.GPSUTCTime = &p.GPSUTCTime
	}
	if set(isoxml.PositionFieldGPSUTCDate) {
		g.GPSUTCDate = &p.GPSUTCDate
	}
	return g
}

func goldenValues(t *testing.T, values [][3]json.Number) []goldenValue {
	t.Helper()
	out := make([]goldenValue, 0, len(values))
	for _, v := range values {
		index, err := v[0].Int64()
		require.NoError(t, err)
		raw, err := v[1].Int64()
		require.NoError(t, err)
		scaled, err := v[2].Float64()
		require.NoError(t, err)
		out = append(out, goldenValue{DLV: int(index), Raw: int32(raw), Scaled: scaled})
	}
	return out
}

// TestTimeLog_MatchesJavaDecoder decodes every TLG of the fixtures that have
// binary time logs and compares each record with what IO-Tool's Java decoder
// produced, up to the first record Java found damaged: time, position, raw
// values, scaling and scaled values.
func TestTimeLog_MatchesJavaDecoder(t *testing.T) {
	for _, fixture := range []string{"kverneland-imt-timelog", "synthetic-timelog"} {
		t.Run(fixture, func(t *testing.T) {
			golden := loadGolden(t, fixture)
			zone, err := time.LoadLocation(golden.Zone)
			require.NoError(t, err)
			set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, fixture))
			require.NoError(t, err)

			var refs []isoxml.BinaryFileReference
			for _, ref := range set.BinaryFiles() {
				if ref.Kind == isoxml.BinaryFileKindTimeLog {
					refs = append(refs, ref)
				}
			}
			require.Len(t, refs, len(golden.TimeLogs))
			for i, want := range golden.TimeLogs {
				require.Equal(t, want.Name, refs[i].Name)
				t.Run(want.Name, func(t *testing.T) {
					compareTimeLog(t, set, &refs[i], want, zone)
				})
			}
		})
	}
}

func compareTimeLog(t *testing.T, set *isoxml.TaskDataSet, ref *isoxml.BinaryFileReference, want goldenTimeLog, zone *time.Location) {
	t.Helper()
	dec, err := set.OpenTimeLog(ref)
	require.NoError(t, err)
	defer func() { require.NoError(t, dec.Close()) }()
	header := dec.Header()

	sources := make([]*isoxml.DataLogValueSource, len(header.DataLogValues))
	for i, dlv := range header.DataLogValues {
		sources[i], err = set.TaskData.DescribeDataLogValue(dlv, nil)
		require.NoError(t, err)
	}
	for _, col := range want.Columns {
		src := sources[col.DLV]
		assert.Equal(t, col.DDI, src.DDI, "DLV %d", col.DLV)
		assert.Equal(t, col.Designator, src.Designator, "DLV %d", col.DLV)
		assert.Equal(t, col.Unit, src.Scaling.Unit, "DLV %d", col.DLV)
		assert.Equal(t, col.Scale, src.Scaling.Scale, "DLV %d", col.DLV)
		assert.Equal(t, col.Offset, src.Scaling.Offset, "DLV %d", col.DLV)
		assert.Equal(t, col.Decimals, src.Scaling.NumberOfDecimals, "DLV %d", col.DLV)
	}

	// Java's records up to the first it found damaged are the records read
	// by the layout; strictly, that record is the first error.
	intact := slices.IndexFunc(want.Records, func(r goldenRecord) bool { return javaDamaged(t, r.Issue) })
	if intact < 0 {
		intact = len(want.Records)
	}
	var got []*isoxml.TimeLogRecord
	var gotErr error
	for rec, err := range dec.Records() {
		if err != nil {
			gotErr = err
			break
		}
		got = append(got, rec)
	}
	require.NotEmpty(t, want.Records)
	require.Len(t, got, intact)
	if intact < len(want.Records) {
		var recErr *isoxml.TimeLogRecordError
		require.ErrorAs(t, gotErr, &recErr)
		assert.Equal(t, intact+1, recErr.Record)
	} else {
		require.NoError(t, gotErr)
	}
	for i := range intact {
		w, rec := &want.Records[i], got[i]
		require.NotNil(t, w.Days, "record %d", i)
		require.True(t, rec.HasTime, "record %d", i)
		assert.Equal(t, *w.Days, rec.Time.Days, "record %d", i)
		assert.Equal(t, w.MS, rec.Time.Milliseconds, "record %d", i)
		assertTime(t, w.UTC, rec.Time, time.UTC, i)
		assertTime(t, w.Local, rec.Time, zone, i)
		assert.Equal(t, w.Position, positionOf(rec.Position), "record %d", i)
		assert.Equal(t, goldenValues(t, w.Values), valuesOf(rec, sources), "record %d", i)
		for _, v := range rec.Values {
			assert.Equal(t, sources[v.Index].DDI, v.DDI, "record %d, DLV %d", i, v.Index)
		}
	}
}

func assertTime(t *testing.T, want string, got isoxml.TimeLogTime, loc *time.Location, record int) {
	t.Helper()
	wantTime, err := time.Parse(time.RFC3339Nano, want)
	require.NoError(t, err)
	gotTime, err := got.Time(loc)
	require.NoError(t, err)
	assert.True(t, wantTime.Equal(gotTime), "record %d: want %s, got %s", record, wantTime, gotTime)
}

// valuesOf lists a record's values like the Java decoder keeps them: one
// per DLV index, the later one winning, in index order.
func valuesOf(rec *isoxml.TimeLogRecord, sources []*isoxml.DataLogValueSource) []goldenValue {
	out := []goldenValue{}
	for index := range sources {
		raw, ok := rec.Value(index)
		if !ok {
			continue
		}
		out = append(out, goldenValue{DLV: index, Raw: raw, Scaled: sources[index].Scaling.Apply(int64(raw))})
	}
	slices.SortFunc(out, func(a, b goldenValue) int { return a.DLV - b.DLV })
	return out
}

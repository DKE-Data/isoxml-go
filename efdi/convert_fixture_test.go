package efdi_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

var updateConvertFixture = flag.Bool("update-convert-fixture", false,
	"rewrite testdata/convert/synthetic-isoxml from syntheticISOXMLFiles")

const syntheticISOXMLDir = "testdata/convert/synthetic-isoxml"

// TestSyntheticISOXML_MatchesSource keeps the committed synthetic ISOXML
// set in step with the Go source below. Run `go test -run
// TestSyntheticISOXML -update-convert-fixture` after changing the source,
// then rewrite the goldens with -update-goldens (testdata/convert/README.md).
func TestSyntheticISOXML_MatchesSource(t *testing.T) {
	want := syntheticISOXMLFiles(t)
	if *updateConvertFixture {
		require.NoError(t, os.RemoveAll(syntheticISOXMLDir))
		require.NoError(t, os.MkdirAll(syntheticISOXMLDir, 0o755))
		for name, data := range want {
			require.NoError(t, os.WriteFile(filepath.Join(syntheticISOXMLDir, name), data, 0o600))
		}
	}
	entries, err := os.ReadDir(syntheticISOXMLDir)
	require.NoError(t, err)
	require.Len(t, entries, len(want))
	for name, data := range want {
		got, err := os.ReadFile(filepath.Join(syntheticISOXMLDir, name))
		require.NoError(t, err)
		assert.Equal(t, data, got, "%s differs from syntheticISOXMLFiles; run with -update-convert-fixture", name)
	}
}

// syntheticISOXMLTaskData is an invented ISOXML set with one time log. It covers
// what the public fixtures do not: negative IDs (a task controller's set),
// a value logged from a parameter group (DDI DFFE), a device that no value
// refers to, and every position value a record can store except the GPS
// UTC time and date.
const syntheticISOXMLTaskData = `<?xml version="1.0" encoding="UTF-8"?>
<ISO11783_TaskData VersionMajor="4" VersionMinor="3" DataTransferOrigin="2" lang="de"
    ManagementSoftwareManufacturer="isoxml-go test data" ManagementSoftwareVersion="0.1"
    TaskControllerManufacturer="Invented TC" TaskControllerVersion="7">
  <DVC A="DVC-1" B="Invented seeder" C="4.5" D="A00086000DF95501" E="SEED-7" F="31303030303030" G="FF000000406564">
    <DET A="DET-1" B="1" C="1" D="Seeder" E="0" F="0">
      <DOR A="10"/>
      <DOR A="11"/>
      <DOR A="13"/>
    </DET>
    <DET A="DET-2" B="2" C="4" D="Row 1" E="1" F="1">
      <DOR A="12"/>
    </DET>
    <DPD A="10" B="0006" C="1" D="9" E="Seed rate" F="20"/>
    <DPD A="11" B="DFFE" C="0" D="1" E="Raw PGN"/>
    <DPD A="12" B="00A1" C="0" D="8"/>
    <DPT A="13" B="0086" C="-1500" D="Offset x" E="21"/>
    <DVP A="20" B="-5" C="0.001" D="3" E="kg/ha"/>
    <DVP A="21" B="0" C="1" D="0" E="mm"/>
  </DVC>
  <DVC A="DVC-2" B="Invented tractor" D="A00084000DF95502" F="32303030303030" G="FF000000406564">
    <DET A="DET-3" B="1" C="1" D="Tractor" E="0" F="0">
      <DOR A="5"/>
    </DET>
    <DPD A="5" B="0397" C="0" D="1"/>
  </DVC>
  <DVC A="DVC-3" B="Unused trailer" D="A00084000DF95503" F="33303030303030" G="FF000000406564">
    <DET A="DET-4" B="1" C="1" E="0" F="0"/>
  </DVC>
  <TSK A="TSK-1" B="Seeding" G="4">
    <TLG A="TLG00001" C="1"/>
  </TSK>
</ISO11783_TaskData>
`

const syntheticTimeLogHeader = `<?xml version="1.0" encoding="UTF-8"?>
<TIM A="" D="4">
  <PTN A="" B="" C="" D="" E="" F="" G=""/>
  <DLV A="0006" B="" C="DET-1"/>
  <DLV A="DFFE" B="" C="DET-1" D="61184" E="8" F="23"/>
  <DLV A="00A1" B="" C="DET-2"/>
  <DLV A="0397" B="" C="DET-3"/>
</TIM>
`

func syntheticISOXMLFiles(t *testing.T) map[string][]byte {
	t.Helper()
	header, err := isoxml.ParseTimeLogHeader(bytes.NewReader([]byte(syntheticTimeLogHeader)))
	require.NoError(t, err)
	var bin bytes.Buffer
	enc := isoxml.NewTimeLogEncoder(header, &bin)
	logged := header.Logged
	// Local wall clock times written as UTC; 02:30 on 2025-10-26 occurs
	// twice in Europe/Berlin.
	at := func(hour, minute, second, ms int) isoxml.TimeLogTime {
		tt, err := isoxml.TimeLogTimeOf(time.Date(2025, time.October, 26, hour, minute, second, ms*int(time.Millisecond), time.UTC))
		require.NoError(t, err)
		return tt
	}
	type value struct {
		index int
		raw   int32
	}
	records := []struct {
		time       isoxml.TimeLogTime
		north      float64
		east       float64
		up         int32
		status     uint8
		pdop, hdop float32
		satellites uint8
		values     []value
	}{
		{at(1, 59, 58, 0), 52.1234567, 8.7654321, 61250, 4, 1.2, 0.8, 14, []value{{0, 120000}, {1, -2}, {2, 1}, {3, 5000}}},
		{at(2, 30, 0, 250), 52.1234570, 8.7654330, 61240, 4, 1.2, 0.8, 14, []value{{0, 121000}, {2, 0}}},
		{at(2, 30, 1, 0), -33.8688197, -151.2092955, -1200, 255, 25.5, 12.7, 200, nil},
		{at(2, 30, 2, 999), 52.1234590, 8.7654350, 61230, 2, 0.9, 0.6, 9, []value{{3, -7}, {0, 5}, {3, 2147483647}}},
		{at(23, 59, 59, 999), 52.1234600, 8.7654360, 0, 15, 0, 0, 0, []value{{1, -2147483648}}},
	}
	for _, r := range records {
		rec := &isoxml.TimeLogRecord{
			HasTime: true,
			Time:    r.time,
			Position: isoxml.TimeLogPosition{
				Fields: logged, North: r.north, East: r.east, Up: r.up, Status: r.status,
				PDOP: r.pdop, HDOP: r.hdop, Satellites: r.satellites,
			},
		}
		for _, v := range r.values {
			rec.Values = append(rec.Values, isoxml.TimeLogValue{Index: v.index, DDI: header.DDIs[v.index], Raw: v.raw})
		}
		require.NoError(t, enc.Encode(rec))
	}
	require.NoError(t, enc.Flush())
	return map[string][]byte{
		"TASKDATA.XML": []byte(syntheticISOXMLTaskData),
		"TLG00001.XML": []byte(syntheticTimeLogHeader),
		"TLG00001.BIN": bin.Bytes(),
	}
}

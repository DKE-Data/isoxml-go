package efdi_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// largeTaskData is the TASKDATA.XML of a generated set: one device with one
// element, and a task with the time logs.
const largeTaskData = `<ISO11783_TaskData VersionMajor="4" VersionMinor="3"
    ManagementSoftwareManufacturer="m" ManagementSoftwareVersion="1" DataTransferOrigin="1">
  <DVC A="DVC1" B="Harvester" D="A00086000DF95501" F="31" G="FF000000406564">
    <DET A="DET1" B="1" C="1" E="0" F="0"/>
  </DVC>
  <TSK A="TSK1" G="4">%s</TSK>
</ISO11783_TaskData>`

// largeHeader logs north, east and the given number of values of DET1.
func largeHeader(t testing.TB, values int) *isoxml.TimeLogHeader {
	t.Helper()
	var dlvs strings.Builder
	for i := range values {
		fmt.Fprintf(&dlvs, `<DLV A="%04X" B="" C="DET1"/>`, 0x0054+i)
	}
	h, err := isoxml.ParseTimeLogHeader(strings.NewReader(`<TIM A="" D="4"><PTN A="" B=""/>` + dlvs.String() + `</TIM>`))
	require.NoError(t, err)
	return h
}

// writeLargeSet writes a transfer set with the given time logs of the
// given number of records each, one second apart, every record logging
// every value of the header. It writes record by record, so the set may
// be larger than memory.
func writeLargeSet(t testing.TB, w *isoxml.SetWriter, timeLogs, records int, header *isoxml.TimeLogHeader) {
	t.Helper()
	var tlgs strings.Builder
	start := time.Date(2026, 6, 1, 6, 0, 0, 0, time.UTC)
	for l := range timeLogs {
		tlg := &isoxml.TimeLog{Filename: fmt.Sprintf("TLG%05d", l+1), TimeLogType: isoxml.TimeLogTypeBinary1}
		fmt.Fprintf(&tlgs, `<TLG A="%s" C="1"/>`, tlg.Filename)
		enc, err := w.CreateTimeLog(tlg, header)
		require.NoError(t, err)
		rec := &isoxml.TimeLogRecord{HasTime: true, Position: isoxml.TimeLogPosition{Fields: header.Logged}}
		for i := range header.DataLogValues {
			rec.Values = append(rec.Values, isoxml.TimeLogValue{Index: i, DDI: header.DDIs[i]})
		}
		for i := range records {
			rec.Time, err = isoxml.TimeLogTimeOf(start.Add(time.Duration(i) * time.Second))
			require.NoError(t, err)
			rec.Position.North = 52 + float64(i%1000)*1e-5
			rec.Position.East = 8 + float64(i%997)*1e-5
			for v := range rec.Values {
				rec.Values[v].Raw = int32(i*(v+1)) % 100_000 //nolint:gosec // G115: test data.
			}
			require.NoError(t, enc.Encode(rec))
		}
		require.NoError(t, enc.Close())
	}
	require.NoError(t, w.WriteTaskData(mustTaskData(t, fmt.Sprintf(largeTaskData, tlgs.String()))))
}

func mustTaskData(t testing.TB, xml string) *isoxml.ISO11783TaskData {
	t.Helper()
	td, err := isoxml.UnmarshalTaskData([]byte(xml))
	require.NoError(t, err)
	return td
}

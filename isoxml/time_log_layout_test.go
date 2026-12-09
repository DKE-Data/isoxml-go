package isoxml_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// TestTimeLogDecoder_RecordTimesNeedNotIncrease decodes time logs whose
// record times jump: a task paused over a long weekend and a clock set back
// by two hours. Every record is read by the layout, as written.
func TestTimeLogDecoder_RecordTimesNeedNotIncrease(t *testing.T) {
	const hour = 3_600_000
	for name, times := range map[string][]isoxml.TimeLogTime{
		"gap of more than three days": {
			{Days: 16950, Milliseconds: 8 * hour},
			{Days: 16950, Milliseconds: 9 * hour},
			{Days: 16954, Milliseconds: 7 * hour},
			{Days: 16954, Milliseconds: 7*hour + 1000},
		},
		"step back of more than an hour": {
			{Days: 16950, Milliseconds: 12 * hour},
			{Days: 16950, Milliseconds: 12*hour + 1000},
			{Days: 16950, Milliseconds: 10 * hour},
			{Days: 16950, Milliseconds: 10*hour + 1000},
		},
		"step back by days": {
			{Days: 16954, Milliseconds: 8 * hour},
			{Days: 16950, Milliseconds: 8 * hour},
		},
	} {
		t.Run(name, func(t *testing.T) {
			header := everyFieldHeader()
			records := make([]*isoxml.TimeLogRecord, 0, len(times))
			var offset int64
			for i, tm := range times {
				rec := &isoxml.TimeLogRecord{Offset: offset, HasTime: true, Time: tm,
					Position: isoxml.TimeLogPosition{Fields: header.Logged, North: 52.5, East: 13.25, Up: int32(i),
						Status: 1, PDOP: 1.5, HDOP: 0.5, Satellites: 9, GPSUTCTime: 1000, GPSUTCDate: tm.Days},
					Values: []isoxml.TimeLogValue{{Index: 0, DDI: 0x43, Raw: int32(i)}, {Index: 2, DDI: 0xE001, Raw: -int32(i)}}}
				records = append(records, rec)
				offset += int64(len(encodeAll(t, header, []*isoxml.TimeLogRecord{rec})))
			}
			data := encodeAll(t, header, records)

			var got []*isoxml.TimeLogRecord
			for rec, err := range isoxml.NewTimeLogDecoder(header, bytes.NewReader(data)).Records() {
				require.NoError(t, err)
				got = append(got, rec)
			}
			assert.Equal(t, records, got)
		})
	}
}

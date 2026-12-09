package isoxml_test

import (
	"bytes"
	"testing"
	"testing/fstest"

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

// brokenTimeLog has four records: the second with a value index the header
// (oneValueHeader) lacks, the fourth cut off.
func brokenTimeLog() (data tlgBytes, offsets []int64) {
	data = tlgBytes(nil).time(10, 1000).values([2]int32{0, 1})
	offsets = append(offsets, int64(len(data)))
	data = data.time(10, 2000).values([2]int32{9, 2})
	offsets = append(offsets, int64(len(data)))
	data = data.time(10, 3000).values([2]int32{0, 3})
	offsets = append(offsets, int64(len(data)))
	data = data.time(10, 4000)
	return data, offsets
}

const oneValueHeader = `<TIM A="" D="4"><DLV A="0043" B="" C="DET-1"/></TIM>`

func TestTimeLogDecoder_StrictFailsOnBrokenRecords(t *testing.T) {
	data, offsets := brokenTimeLog()
	dec := isoxml.NewTimeLogDecoder(mustHeader(t, oneValueHeader), bytes.NewReader(data))
	_, err := dec.Next()
	require.NoError(t, err)
	_, err = dec.Next()
	requireRecordError(t, err, 2, offsets[0], isoxml.TimeLogIssueValueIndex)
	_, err = dec.Next()
	require.NoError(t, err)
	_, err = dec.Next()
	requireRecordError(t, err, 4, offsets[2], isoxml.TimeLogIssueTruncated)
}

func TestTimeLogDecoder_RelaxedSkipsBrokenRecords(t *testing.T) {
	data, offsets := brokenTimeLog()
	var w isoxml.Warnings
	var got []int32
	for rec, err := range isoxml.NewTimeLogDecoder(mustHeader(t, oneValueHeader), bytes.NewReader(data), isoxml.Relaxed(&w)).Records() {
		require.NoError(t, err)
		got = append(got, rec.Time.Milliseconds)
	}
	assert.Equal(t, []int32{1000, 3000}, got)

	require.Len(t, w.List(), 2)
	for i, want := range []isoxml.TimeLogRecordError{
		{Record: 2, Offset: offsets[0], Issue: isoxml.TimeLogIssueValueIndex},
		{Record: 4, Offset: offsets[2], Issue: isoxml.TimeLogIssueTruncated},
	} {
		x := w.List()[i]
		assert.Equal(t, isoxml.WarningSkippedRecord, x.Kind)
		assert.Equal(t, want.Record, x.Record)
		assert.Empty(t, x.File)
		assert.Equal(t, "skipped record: "+want.Error(), x.String())
		var recErr *isoxml.TimeLogRecordError
		require.ErrorAs(t, x.Err, &recErr)
		assert.Equal(t, want, *recErr)
	}

	// nil Warnings drops them.
	n := 0
	for _, err := range isoxml.NewTimeLogDecoder(mustHeader(t, oneValueHeader), bytes.NewReader(data), isoxml.Relaxed(nil)).Records() {
		require.NoError(t, err)
		n++
	}
	assert.Equal(t, 2, n)
}

func TestTimeLogDecoder_RelaxedWarningsAreCapped(t *testing.T) {
	var data tlgBytes
	for i := range int32(250) {
		data = data.time(10, i).values([2]int32{0, i})
		if i%2 == 1 {
			data = data.time(10, i).values([2]int32{7, i})
		}
	}
	w := isoxml.Warnings{}
	n := 0
	for _, err := range isoxml.NewTimeLogDecoder(mustHeader(t, oneValueHeader), bytes.NewReader(data), isoxml.Relaxed(&w)).Records() {
		require.NoError(t, err)
		n++
	}
	assert.Equal(t, 250, n)
	assert.Len(t, w.List(), isoxml.DefaultMaxWarnings)
	assert.Equal(t, 125-isoxml.DefaultMaxWarnings, w.Dropped())
	assert.Equal(t, 125, w.Len())
}

func TestTaskDataSet_OpenTimeLogRelaxed(t *testing.T) {
	data, offsets := brokenTimeLog()
	fsys := fstest.MapFS{
		"TASKDATA.XML": {Data: []byte(`<ISO11783_TaskData VersionMajor="4"><TSK A="TSK1" G="4">` +
			`<TLG A="TLG00001" C="1"/></TSK></ISO11783_TaskData>`)},
		"TLG00001.XML": {Data: []byte(oneValueHeader)},
		"TLG00001.BIN": {Data: data},
	}
	// A relaxed set does not relax its time logs.
	var setWarnings isoxml.Warnings
	set, err := isoxml.ReadTaskDataSet(fsys, isoxml.Relaxed(&setWarnings))
	require.NoError(t, err)
	ref := &set.BinaryFiles()[0]
	dec, err := set.OpenTimeLog(ref)
	require.NoError(t, err)
	var strictErr error
	for _, err := range dec.Records() {
		strictErr = err
	}
	requireRecordError(t, strictErr, 2, offsets[0], isoxml.TimeLogIssueValueIndex)
	require.NoError(t, dec.Close())

	var w isoxml.Warnings
	dec, err = set.OpenTimeLog(ref, isoxml.Relaxed(&w))
	require.NoError(t, err)
	n := 0
	for _, err := range dec.Records() {
		require.NoError(t, err)
		n++
	}
	require.NoError(t, dec.Close())
	assert.Equal(t, 2, n)
	assert.Zero(t, setWarnings.Len())
	require.Len(t, w.List(), 2)
	assert.Equal(t, "TLG00001.BIN", w.List()[0].File)
	assert.Equal(t, "TLG00001.BIN: skipped record: invalid time log record: record 2 at byte 12: value index out of range",
		w.List()[0].String())
	assert.Equal(t, "TLG00001.BIN: skipped record: invalid time log record: record 4 at byte 36: truncated record",
		w.List()[1].String())
}

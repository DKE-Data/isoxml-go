package isoxml

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"time"
)

// ErrReadingTimeLog wraps an I/O error while reading a binary time log.
var ErrReadingTimeLog = errors.New("reading time log")

// TimeLogTime is the start time of a time log record as the binary file
// stores it: days since 1980-01-01 and milliseconds since midnight. ISO
// 11783-10 does not state a time zone; task controllers log local time.
type TimeLogTime struct {
	Days         uint16
	Milliseconds int32
}

// Time returns the time in loc. A nil loc returns ErrNoTimezone, because
// the binary file carries no zone and the library does not guess one.
//
// Daylight saving transitions resolve as Java's LocalDateTime.atZone does,
// so the times equal IO-Tool's: a wall clock time that occurs twice takes
// the earlier instant, and one that falls into a gap moves forward by the
// length of the gap.
func (t TimeLogTime) Time(loc *time.Location) (time.Time, error) {
	if loc == nil {
		return time.Time{}, fmt.Errorf("%w: time log record", ErrNoTimezone)
	}
	// The wall clock time, written as if it were UTC.
	wall := time.Date(1980, time.January, 1+int(t.Days), 0, 0, 0, int(t.Milliseconds)*int(time.Millisecond), time.UTC)
	return resolveWallClock(wall, loc), nil
}

// resolveWallClock returns the instant at which the clocks in loc show
// wall, a wall clock time written as UTC. It assumes that loc changes its
// offset at most once within a day of wall.
func resolveWallClock(wall time.Time, loc *time.Location) time.Time {
	const day = 24 * time.Hour
	_, before := wall.Add(-day).In(loc).Zone()
	_, after := wall.Add(day).In(loc).Zone()
	var valid []time.Time
	for _, offset := range []int{before, after} {
		at := wall.Add(-time.Duration(offset) * time.Second)
		if _, o := at.In(loc).Zone(); o == offset && !slices.ContainsFunc(valid, at.Equal) {
			valid = append(valid, at)
		}
	}
	if len(valid) == 0 {
		// In a gap: wall + (after - before) at the later offset.
		return wall.Add(-time.Duration(before) * time.Second).In(loc)
	}
	return slices.MinFunc(valid, time.Time.Compare).In(loc)
}

// TimeLogIssue names something wrong with a record. The decoder keeps
// going after every issue except TimeLogIssueTruncated, and resynchronises
// on the next plausible record time, as IO-Tool's decoder does.
type TimeLogIssue string

const (
	// TimeLogIssueSkippedBytes: bytes before the record's time were skipped
	// because they did not form a plausible time (see TimeLogDecoder).
	TimeLogIssueSkippedBytes TimeLogIssue = "skipped bytes"
	// TimeLogIssueSameTime: the record has the same time as the previous one.
	TimeLogIssueSameTime TimeLogIssue = "same time as previous record"
	// TimeLogIssueEarlierTime: the record is earlier than the previous one
	// on the same day.
	TimeLogIssueEarlierTime TimeLogIssue = "earlier time than previous record"
	// TimeLogIssueTruncated: the file ends inside the record. The record
	// holds what was read; it is the last one.
	TimeLogIssueTruncated TimeLogIssue = "truncated record"
	// TimeLogIssueValueIndex: a value index has no DLV in the header. The
	// record holds the values before it; decoding resumes after it.
	TimeLogIssueValueIndex TimeLogIssue = "value index out of range"
)

// TimeLogValue is one logged value of a record.
type TimeLogValue struct {
	// Index is the position of the value's DLV in TimeLogHeader.DataLogValues.
	Index int
	// DDI is the DLV's ProcessDataDDI.
	DDI uint16
	// Raw is the value as logged, before scaling (see ValueScaling).
	Raw int32
}

// TimeLogRecord is one record of a binary time log.
type TimeLogRecord struct {
	// Offset is the byte offset of the record's time in the binary file.
	Offset int64
	// HasTime is false only for a truncated last record whose time could
	// not be read.
	HasTime bool
	Time    TimeLogTime
	// Position holds the logged position values and those the header
	// fixes, as far as they were read.
	Position TimeLogPosition
	// Values are the logged values in file order.
	Values []TimeLogValue
	// Issue is empty for a well-formed record.
	Issue TimeLogIssue
	// SkippedBytes is the number of bytes skipped before the record's time.
	SkippedBytes int
}

// Value returns the raw value logged for the DLV with the given index. When
// a record logs an index twice, the later value wins.
func (r *TimeLogRecord) Value(index int) (int32, bool) {
	for _, v := range slices.Backward(r.Values) {
		if v.Index == index {
			return v.Raw, true
		}
	}
	return 0, false
}

// TimeLogDecoder streams the records of a binary time log (TLGnnnnn.BIN).
// It holds one record at a time, so memory use does not grow with the file.
//
// Each record is the time (int32 milliseconds, uint16 days), the position
// values the header logs, a uint8 value count and that many pairs of a
// uint8 DLV index and an int32 value, all little-endian.
//
// The decoder matches IO-Tool's Java decoder record for record, including
// damaged files, with three differences: it accepts a header without a PTN,
// it decodes a file without any complete record instead of rejecting it,
// and it rejects a header with an invalid DDI or fixed position value
// instead of reading it as zero. After the first record, a record's time is accepted only
// if its day is the previous record's day or up to three days later, and,
// on the same day, it is at most an hour earlier. Otherwise the decoder
// skips one byte at a time until such a time follows, and reports
// TimeLogIssueSkippedBytes.
type TimeLogDecoder struct {
	header  *TimeLogHeader
	r       *bufio.Reader
	closer  io.Closer
	offset  int64
	last    TimeLogTime
	hasLast bool
	done    bool
}

// NewTimeLogDecoder decodes the binary records in r with the layout header
// defines.
func NewTimeLogDecoder(header *TimeLogHeader, r io.Reader) *TimeLogDecoder {
	return &TimeLogDecoder{header: header, r: bufio.NewReader(r)}
}

// Header returns the header the decoder decodes with.
func (d *TimeLogDecoder) Header() *TimeLogHeader {
	return d.header
}

// Close closes the binary file when the decoder opened it
// (TaskDataSet.OpenTimeLog), and does nothing otherwise.
func (d *TimeLogDecoder) Close() error {
	if d.closer == nil {
		return nil
	}
	return d.closer.Close()
}

// errShortRead marks the end of the input inside a field.
var errShortRead = errors.New("short read")

// Next returns the next record, or io.EOF after the last one. Damaged
// records are returned with an Issue, not as errors; errors are I/O errors
// of the underlying reader.
func (d *TimeLogDecoder) Next() (*TimeLogRecord, error) {
	if d.done {
		return nil, io.EOF
	}
	if _, err := d.r.Peek(1); err != nil {
		d.done = true
		if errors.Is(err, io.EOF) {
			return nil, io.EOF
		}
		return nil, fmt.Errorf("%w: %w", ErrReadingTimeLog, err)
	}
	rec := &TimeLogRecord{Offset: d.offset}
	err := d.readTime(rec)
	if err == nil {
		err = d.readPosition(rec)
	}
	if err == nil {
		err = d.readValues(rec)
	}
	switch {
	case errors.Is(err, errShortRead):
		rec.Issue = TimeLogIssueTruncated
		d.done = true
	case err != nil:
		d.done = true
		return nil, fmt.Errorf("%w: %w", ErrReadingTimeLog, err)
	}
	return rec, nil
}

// Records iterates over the remaining records. It stops after the first
// error.
func (d *TimeLogDecoder) Records() iter.Seq2[*TimeLogRecord, error] {
	return func(yield func(*TimeLogRecord, error) bool) {
		for {
			rec, err := d.Next()
			if errors.Is(err, io.EOF) {
				return
			}
			if !yield(rec, err) || err != nil {
				return
			}
		}
	}
}

const (
	// degreeResolution is the value of one raw unit of latitude and longitude.
	degreeResolution = 1e-7
	// dopResolution is the value of one raw unit of PDOP and HDOP.
	dopResolution float32 = 0.1

	timeSize = 6
	// maxEarlierMilliseconds is how much earlier than the previous record a
	// record on the same day may be before the decoder resynchronises.
	maxEarlierMilliseconds = 3_600_000
	// maxLaterDays is how many days after the previous record a record may
	// be before the decoder resynchronises.
	maxLaterDays = 3
)

func (d *TimeLogDecoder) readTime(rec *TimeLogRecord) error {
	for {
		b, err := d.r.Peek(timeSize)
		if len(b) < timeSize {
			if errors.Is(err, io.EOF) {
				return errShortRead
			}
			return err
		}
		t := TimeLogTime{
			Milliseconds: int32(binary.LittleEndian.Uint32(b)), //nolint:gosec // G115: the field is a signed int32
			Days:         binary.LittleEndian.Uint16(b[4:]),
		}
		if !d.hasLast || d.plausible(t) {
			if _, err := d.r.Discard(timeSize); err != nil {
				return err
			}
			rec.Offset = d.offset
			d.offset += timeSize
			d.accept(rec, t)
			return nil
		}
		if _, err := d.r.Discard(1); err != nil {
			return err
		}
		d.offset++
		rec.SkippedBytes++
	}
}

func (d *TimeLogDecoder) plausible(t TimeLogTime) bool {
	days, lastDays := int(t.Days), int(d.last.Days)
	if days < lastDays || days > lastDays+maxLaterDays {
		return false
	}
	// int32 arithmetic on purpose: it wraps like the Java decoder's.
	return days != lastDays || t.Milliseconds >= d.last.Milliseconds-maxEarlierMilliseconds
}

func (d *TimeLogDecoder) accept(rec *TimeLogRecord, t TimeLogTime) {
	rec.HasTime = true
	rec.Time = t
	switch {
	case rec.SkippedBytes > 0:
		rec.Issue = TimeLogIssueSkippedBytes
	case !d.hasLast:
	case t == d.last:
		rec.Issue = TimeLogIssueSameTime
	case t.Days == d.last.Days && t.Milliseconds < d.last.Milliseconds:
		rec.Issue = TimeLogIssueEarlierTime
	}
	d.last = t
	d.hasLast = true
}

func (d *TimeLogDecoder) read(n int) ([]byte, error) {
	b, err := d.r.Peek(n)
	if len(b) < n {
		if errors.Is(err, io.EOF) {
			return nil, errShortRead
		}
		return nil, err
	}
	if _, err := d.r.Discard(n); err != nil {
		return nil, err
	}
	d.offset += int64(n)
	return b, nil
}

//nolint:gosec // G115: the conversions reinterpret little-endian fields with the signedness ISO 11783-10 gives them
func (d *TimeLogDecoder) readPosition(rec *TimeLogRecord) error {
	h := d.header
	p := &rec.Position
	for _, l := range positionLayout {
		switch {
		case h.Logged.Has(l.field):
		case h.Fixed.Fields.Has(l.field):
			p.copyField(&h.Fixed, l.field)
			continue
		default:
			continue
		}
		b, err := d.read(l.size)
		if err != nil {
			return err
		}
		switch l.field {
		case PositionFieldNorth:
			p.North = float64(int32(binary.LittleEndian.Uint32(b))) * degreeResolution
		case PositionFieldEast:
			p.East = float64(int32(binary.LittleEndian.Uint32(b))) * degreeResolution
		case PositionFieldUp:
			p.Up = int32(binary.LittleEndian.Uint32(b))
		case PositionFieldStatus:
			p.Status = b[0]
		case PositionFieldPDOP:
			p.PDOP = float32(int16(binary.LittleEndian.Uint16(b))) * dopResolution
		case PositionFieldHDOP:
			p.HDOP = float32(int16(binary.LittleEndian.Uint16(b))) * dopResolution
		case PositionFieldSatellites:
			p.Satellites = b[0]
		case PositionFieldGPSUTCTime:
			p.GPSUTCTime = binary.LittleEndian.Uint32(b)
		case PositionFieldGPSUTCDate:
			p.GPSUTCDate = binary.LittleEndian.Uint16(b)
		}
		p.Fields |= l.field
	}
	return nil
}

func (p *TimeLogPosition) copyField(from *TimeLogPosition, field PositionField) {
	switch field {
	case PositionFieldNorth:
		p.North = from.North
	case PositionFieldEast:
		p.East = from.East
	case PositionFieldUp:
		p.Up = from.Up
	case PositionFieldStatus:
		p.Status = from.Status
	case PositionFieldPDOP:
		p.PDOP = from.PDOP
	case PositionFieldHDOP:
		p.HDOP = from.HDOP
	case PositionFieldSatellites:
		p.Satellites = from.Satellites
	case PositionFieldGPSUTCTime:
		p.GPSUTCTime = from.GPSUTCTime
	case PositionFieldGPSUTCDate:
		p.GPSUTCDate = from.GPSUTCDate
	}
	p.Fields |= field
}

const valuePairSize = 5

func (d *TimeLogDecoder) readValues(rec *TimeLogRecord) error {
	b, err := d.read(1)
	if err != nil {
		return err
	}
	count := int(b[0])
	if count > 0 {
		rec.Values = make([]TimeLogValue, 0, count)
	}
	for range count {
		b, err := d.read(valuePairSize)
		if err != nil {
			return err
		}
		index := int(b[0])
		if index >= len(d.header.DDIs) {
			rec.Issue = TimeLogIssueValueIndex
			return nil
		}
		rec.Values = append(rec.Values, TimeLogValue{
			Index: index,
			DDI:   d.header.DDIs[index],
			Raw:   int32(binary.LittleEndian.Uint32(b[1:])), //nolint:gosec // G115: the field is a signed int32
		})
	}
	return nil
}

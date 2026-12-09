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

// TimeLogIssue names why a record cannot be read whole.
type TimeLogIssue string

const (
	// TimeLogIssueTruncated: the file ends inside the record. It is the last
	// record.
	TimeLogIssueTruncated TimeLogIssue = "truncated record"
	// TimeLogIssueValueIndex: a value index has no DLV in the header.
	// Decoding goes on after the record, whose end its value count gives;
	// when that end lies beyond the end of the file, decoding ends.
	TimeLogIssueValueIndex TimeLogIssue = "value index out of range"
)

// TimeLogRecordError is a record of a binary time log that cannot be read
// whole. It wraps ErrInvalidTimeLogRecord.
type TimeLogRecordError struct {
	// Record is the number of the record in the file, counting from 1 and
	// including the broken records.
	Record int
	// Offset is the byte offset of the record in the file.
	Offset int64
	Issue  TimeLogIssue
}

func (e *TimeLogRecordError) Error() string {
	return fmt.Sprintf("%v: record %d at byte %d: %s", ErrInvalidTimeLogRecord, e.Record, e.Offset, e.Issue)
}

// Unwrap returns ErrInvalidTimeLogRecord.
func (e *TimeLogRecordError) Unwrap() error {
	return ErrInvalidTimeLogRecord
}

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
	// Offset is the byte offset of the record in the binary file.
	Offset int64
	// HasTime is true for every record the decoder returns. The encoder
	// rejects a record without a time.
	HasTime bool
	Time    TimeLogTime
	// Position holds the logged position values and those the header
	// fixes.
	Position TimeLogPosition
	// Values are the logged values in file order.
	Values []TimeLogValue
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
// uint8 DLV index and an int32 value, all little-endian. The decoder reads
// every record by this layout, in file order, whatever its time: records
// may repeat a time, go back in time or jump ahead by days, as a task paused
// over a weekend or a clock set back does.
//
// A record that cannot be read whole is a *TimeLogRecordError: one cut off
// by the end of the file, and one with a value index that the header lacks.
// With Relaxed, the decoder skips such a record instead and adds a warning.
// The layout has no markers to realign on: stray bytes shift every later
// record, which usually shows as a value index the header lacks, and a
// shifted value count that runs past the end of the file ends the decoding
// there. A shifted record can also decode without an error.
type TimeLogDecoder struct {
	header *TimeLogHeader
	r      *bufio.Reader
	closer io.Closer
	offset int64
	// record is the number of records begun, broken ones included.
	record int
	done   bool

	relaxed  bool
	warnings *Warnings
	// file names the binary file in warnings.
	file string
}

// NewTimeLogDecoder decodes the binary records in r with the layout header
// defines. Of the options, only Relaxed applies.
func NewTimeLogDecoder(header *TimeLogHeader, r io.Reader, opts ...ReadOption) *TimeLogDecoder {
	var o readOptions
	for _, opt := range opts {
		opt(&o)
	}
	return &TimeLogDecoder{header: header, r: bufio.NewReader(r), relaxed: o.relaxed, warnings: o.warnings}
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

var (
	// errShortRead marks the end of the input inside a field.
	errShortRead = errors.New("short read")
	// errValueIndex marks a value index that the header lacks.
	errValueIndex = errors.New("value index out of range")
)

// Next returns the next record, or io.EOF after the last one.
//
// A record that cannot be read whole gives a *TimeLogRecordError. Next may
// be called again after it: it goes on with the following record, or
// returns io.EOF after a truncated record. With Relaxed, Next skips such
// records and adds a warning for each. Any other error is an I/O error of
// the underlying reader, wrapped in ErrReadingTimeLog, and ends the
// decoding.
func (d *TimeLogDecoder) Next() (*TimeLogRecord, error) {
	for {
		rec, err := d.next()
		var recErr *TimeLogRecordError
		if d.relaxed && errors.As(err, &recErr) {
			d.warnings.add(&Warning{Kind: WarningSkippedRecord, File: d.file, Record: recErr.Record, Err: err})
			continue
		}
		return rec, err
	}
}

func (d *TimeLogDecoder) next() (*TimeLogRecord, error) {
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
	d.record++
	rec := &TimeLogRecord{Offset: d.offset}
	err := d.readTime(rec)
	if err == nil {
		err = d.readPosition(rec)
	}
	if err == nil {
		err = d.readValues(rec)
	}
	switch {
	case err == nil:
		return rec, nil
	case errors.Is(err, errShortRead):
		d.done = true
		return nil, &TimeLogRecordError{Record: d.record, Offset: rec.Offset, Issue: TimeLogIssueTruncated}
	case errors.Is(err, errValueIndex):
		return nil, &TimeLogRecordError{Record: d.record, Offset: rec.Offset, Issue: TimeLogIssueValueIndex}
	default:
		d.done = true
		return nil, fmt.Errorf("%w: %w", ErrReadingTimeLog, err)
	}
}

// Records iterates over the remaining records. It stops after the first
// error, a *TimeLogRecordError included.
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
)

func (d *TimeLogDecoder) readTime(rec *TimeLogRecord) error {
	b, err := d.read(timeSize)
	if err != nil {
		return err
	}
	rec.HasTime = true
	rec.Time = TimeLogTime{
		Milliseconds: int32(binary.LittleEndian.Uint32(b)), //nolint:gosec // G115: the field is a signed int32
		Days:         binary.LittleEndian.Uint16(b[4:]),
	}
	return nil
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

// readValues reads the value count and the values. A value index that the
// header lacks fails with errValueIndex after the rest of the record is
// read, so that the next record follows; when the file ends inside the
// rest, the decoding ends after the record.
func (d *TimeLogDecoder) readValues(rec *TimeLogRecord) error {
	b, err := d.read(1)
	if err != nil {
		return err
	}
	count := int(b[0])
	if count > 0 {
		rec.Values = make([]TimeLogValue, 0, count)
	}
	badIndex := false
	for range count {
		b, err := d.read(valuePairSize)
		if err != nil {
			if badIndex && errors.Is(err, errShortRead) {
				d.done = true
				return errValueIndex
			}
			return err
		}
		index := int(b[0])
		if index >= len(d.header.DDIs) {
			badIndex = true
		}
		if badIndex {
			continue
		}
		rec.Values = append(rec.Values, TimeLogValue{
			Index: index,
			DDI:   d.header.DDIs[index],
			Raw:   int32(binary.LittleEndian.Uint32(b[1:])), //nolint:gosec // G115: the field is a signed int32
		})
	}
	if badIndex {
		return errValueIndex
	}
	return nil
}

package isoxml

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"time"
)

var (
	// ErrInvalidTimeLogRecord means that a record does not fit the layout
	// of its header: the encoder cannot write it, or the decoder cannot
	// read it whole (see TimeLogRecordError).
	ErrInvalidTimeLogRecord = errors.New("invalid time log record")
	// ErrTimeOutOfRange means that a time cannot be stored in a time log:
	// it lies before 1980-01-01 or more than 65535 days after it.
	ErrTimeOutOfRange = errors.New("time out of the time log range")
)

// maxDataLogValues is the number of DLV columns a time log can index with
// its one-byte value index; IO-Tool's Java writer allows the same.
const maxDataLogValues = 255

// MarshalTimeLogHeader writes h as the XML header of a binary time log
// (TLGnnnnn.XML), with the XML declaration. ParseTimeLogHeader reads it
// back into the same header.
//
// The TIM element gets an empty start (A), because every record stores its
// time, and h.Type, or TimeTypeEffective when it is empty. The PTN element
// lists the logged position attributes with an empty value and the fixed
// ones with theirs; it is left out when there are none. Every DLV gets an
// empty value (B), because the records store the values; its other
// attributes, and attributes and elements the model does not know, are
// written as read. A DLV whose ProcessDataDDI is empty gets h.DDIs at its
// index as four hex digits.
func MarshalTimeLogHeader(h *TimeLogHeader) ([]byte, error) {
	if len(h.DataLogValues) > maxDataLogValues {
		return nil, fmt.Errorf("%w: %d DLVs, at most %d", ErrInvalidTimeLogHeader, len(h.DataLogValues), maxDataLogValues)
	}
	var buf bytes.Buffer
	buf.WriteString(xml.Header)
	e := xml.NewEncoder(&buf)
	e.Indent("", "  ")
	timeType := h.Type
	if timeType == "" {
		timeType = TimeTypeEffective
	}
	tim := xml.StartElement{Name: xml.Name{Local: "TIM"}, Attr: []xml.Attr{
		{Name: xml.Name{Local: "A"}}, {Name: xml.Name{Local: "D"}, Value: string(timeType)},
	}}
	if err := e.EncodeToken(tim); err != nil {
		return nil, err
	}
	if ptn := h.positionAttrs(); len(ptn) > 0 {
		start := xml.StartElement{Name: xml.Name{Local: "PTN"}, Attr: ptn}
		if err := e.EncodeToken(start); err != nil {
			return nil, err
		}
		if err := e.EncodeToken(start.End()); err != nil {
			return nil, err
		}
	}
	for i, dlv := range h.DataLogValues {
		if err := encodeHeaderDLV(e, h, i, dlv); err != nil {
			return nil, err
		}
	}
	if err := e.EncodeToken(tim.End()); err != nil {
		return nil, err
	}
	if err := e.Close(); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

func encodeHeaderDLV(e *xml.Encoder, h *TimeLogHeader, i int, dlv *DataLogValue) error {
	if dlv == nil {
		return fmt.Errorf("%w: DLV %d is nil", ErrInvalidTimeLogHeader, i)
	}
	value := *dlv
	if value.ProcessDataDDI == "" && i < len(h.DDIs) {
		value.ProcessDataDDI = fmt.Sprintf("%04X", h.DDIs[i])
	}
	attrs, err := elementAttrs(reflect.ValueOf(&value).Elem(), &value.node, func(attr string) bool { return attr == "B" })
	if err != nil {
		return err
	}
	return encodeElement(e, xml.StartElement{Name: xml.Name{Local: "DLV"}}, &value, &value.node, attrs)
}

// positionAttrs returns the PTN attributes of the header: logged fields
// empty, fixed ones with their value.
func (h *TimeLogHeader) positionAttrs() []xml.Attr {
	var attrs []xml.Attr
	for _, l := range positionLayout {
		switch {
		case h.Logged.Has(l.field):
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: l.attr}})
		case h.Fixed.Fields.Has(l.field):
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: l.attr}, Value: h.Fixed.format(l.field)})
		}
	}
	return attrs
}

// format returns a fixed position value as ParseTimeLogHeader reads it.
func (p *TimeLogPosition) format(field PositionField) string {
	switch field {
	case PositionFieldNorth:
		return strconv.FormatFloat(p.North, 'f', -1, 64)
	case PositionFieldEast:
		return strconv.FormatFloat(p.East, 'f', -1, 64)
	case PositionFieldUp:
		return strconv.FormatInt(int64(p.Up), 10)
	case PositionFieldStatus:
		return strconv.FormatUint(uint64(p.Status), 10)
	case PositionFieldPDOP:
		return strconv.FormatFloat(float64(p.PDOP), 'f', -1, 32)
	case PositionFieldHDOP:
		return strconv.FormatFloat(float64(p.HDOP), 'f', -1, 32)
	case PositionFieldSatellites:
		return strconv.FormatUint(uint64(p.Satellites), 10)
	case PositionFieldGPSUTCTime:
		return strconv.FormatUint(uint64(p.GPSUTCTime), 10)
	case PositionFieldGPSUTCDate:
		return strconv.FormatUint(uint64(p.GPSUTCDate), 10)
	default:
		return ""
	}
}

// TimeLogTimeOf returns the time log time of t's wall clock in t's
// location. Task controllers log local time, so pass t.In(loc); IO-Tool's
// Java writer stores UTC, which t.UTC() gives. It fails with
// ErrTimeOutOfRange before 1980-01-01 or after day 65535.
func TimeLogTimeOf(t time.Time) (TimeLogTime, error) {
	y, m, d := t.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	days := midnight.Sub(timeLogEpoch).Hours() / hoursPerDay
	if days < 0 || days > math.MaxUint16 {
		return TimeLogTime{}, fmt.Errorf("%w: %s", ErrTimeOutOfRange, t)
	}
	wall := time.Date(y, m, d, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.UTC)
	return TimeLogTime{
		Days:         uint16(days),
		Milliseconds: int32(wall.Sub(midnight).Milliseconds()), //nolint:gosec // less than a day in milliseconds
	}, nil
}

const hoursPerDay = 24

var timeLogEpoch = time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)

// TimeLogEncoder writes binary time log records (TLGnnnnn.BIN) in the
// layout of a header. It is the inverse of TimeLogDecoder: decoding what
// it writes gives back the records, except for their Offset, which
// describes the file read.
type TimeLogEncoder struct {
	header *TimeLogHeader
	w      *bufio.Writer
	closer io.Closer
	buf    []byte
	n      int64
	err    error
}

// NewTimeLogEncoder writes records with the layout header defines to w.
// Call Flush, or Close, when done.
func NewTimeLogEncoder(header *TimeLogHeader, w io.Writer) *TimeLogEncoder {
	return &TimeLogEncoder{header: header, w: bufio.NewWriter(w)}
}

// Header returns the header the encoder writes with.
func (e *TimeLogEncoder) Header() *TimeLogHeader {
	return e.header
}

// Written returns the number of bytes written so far, the size of the
// binary file for the TimeLog's Filelength.
func (e *TimeLogEncoder) Written() int64 {
	return e.n
}

// Encode writes one record: its time, the position values the header logs
// (whatever rec.Position.Fields says; fixed values are not stored), the
// number of values and each value with its index. It fails with
// ErrInvalidTimeLogRecord for a record without a time, with more than 255
// values, with an index the header does not declare, or with a position
// value its binary field cannot hold. North and East round to 10⁻⁷
// degrees, so decoded records are written back unchanged; IO-Tool's Java
// writer truncates instead, which TruncateTimeLogDegrees gives. PDOP and
// HDOP round to 0.1.
func (e *TimeLogEncoder) Encode(rec *TimeLogRecord) error {
	if e.err != nil {
		return e.err
	}
	if !rec.HasTime {
		return fmt.Errorf("%w: record without a time", ErrInvalidTimeLogRecord)
	}
	if len(rec.Values) > math.MaxUint8 {
		return fmt.Errorf("%w: %d values, at most %d", ErrInvalidTimeLogRecord, len(rec.Values), math.MaxUint8)
	}
	le := binary.LittleEndian
	b := le.AppendUint32(e.buf[:0], uint32(rec.Time.Milliseconds)) //nolint:gosec // G115: the field is a signed int32
	b = le.AppendUint16(b, rec.Time.Days)
	b, err := e.appendPosition(b, &rec.Position)
	if err != nil {
		return err
	}
	b = append(b, uint8(len(rec.Values))) //nolint:gosec // G115: at most 255, checked above
	for _, v := range rec.Values {
		if v.Index < 0 || v.Index >= len(e.header.DataLogValues) || v.Index > math.MaxUint8 {
			return fmt.Errorf("%w: value index %d, the header declares %d DLVs", ErrInvalidTimeLogRecord, v.Index,
				len(e.header.DataLogValues))
		}
		b = append(b, byte(v.Index))
		b = le.AppendUint32(b, uint32(v.Raw)) //nolint:gosec // G115: the field is a signed int32
	}
	e.buf = b
	n, err := e.w.Write(b)
	e.n += int64(n)
	if err != nil {
		e.err = fmt.Errorf("%w: %w", ErrWritingFile, err)
	}
	return e.err
}

func (e *TimeLogEncoder) appendPosition(b []byte, p *TimeLogPosition) ([]byte, error) {
	le := binary.LittleEndian
	for _, l := range positionLayout {
		if !e.header.Logged.Has(l.field) {
			continue
		}
		switch l.field {
		case PositionFieldNorth, PositionFieldEast:
			deg := p.North
			if l.field == PositionFieldEast {
				deg = p.East
			}
			raw, ok := roundToInt(deg/degreeResolution, math.MinInt32, math.MaxInt32)
			if !ok {
				return nil, fmt.Errorf("%w: PTN %s %v out of range", ErrInvalidTimeLogRecord, l.attr, deg)
			}
			b = le.AppendUint32(b, uint32(int32(raw))) //nolint:gosec // G115: two's complement of a checked int32
		case PositionFieldUp:
			b = le.AppendUint32(b, uint32(p.Up)) //nolint:gosec // G115: two's complement of a signed field
		case PositionFieldStatus:
			b = append(b, p.Status)
		case PositionFieldPDOP, PositionFieldHDOP:
			dop := p.PDOP
			if l.field == PositionFieldHDOP {
				dop = p.HDOP
			}
			raw, ok := roundToInt(float64(dop)/float64(dopResolution), math.MinInt16, math.MaxInt16)
			if !ok {
				return nil, fmt.Errorf("%w: PTN %s %v out of range", ErrInvalidTimeLogRecord, l.attr, dop)
			}
			b = le.AppendUint16(b, uint16(int16(raw))) //nolint:gosec // G115: two's complement of a checked int16
		case PositionFieldSatellites:
			b = append(b, p.Satellites)
		case PositionFieldGPSUTCTime:
			b = le.AppendUint32(b, p.GPSUTCTime)
		case PositionFieldGPSUTCDate:
			b = le.AppendUint16(b, p.GPSUTCDate)
		}
	}
	return b, nil
}

// TruncateTimeLogDegrees returns deg cut toward zero to the 10⁻⁷ degrees a
// time log stores, as IO-Tool's Java writer stores latitude and longitude
// ((int)(deg * 1e7)). Encode writes the result unchanged, so a converter
// that passes its coordinates through it writes Java's bytes.
func TruncateTimeLogDegrees(deg float64) float64 {
	return math.Trunc(deg*(1/degreeResolution)) * degreeResolution
}

// roundToInt rounds x to the nearest integer and reports whether it lies
// in [lo, hi].
func roundToInt(x float64, lo, hi int64) (int64, bool) {
	r := math.Round(x)
	if math.IsNaN(r) || r < float64(lo) || r > float64(hi) {
		return 0, false
	}
	return int64(r), true
}

// Flush writes buffered records to the underlying writer.
func (e *TimeLogEncoder) Flush() error {
	if e.err != nil {
		return e.err
	}
	if err := e.w.Flush(); err != nil {
		e.err = fmt.Errorf("%w: %w", ErrWritingFile, err)
	}
	return e.err
}

// Close flushes the records and closes the binary file when the encoder
// opened it (SetWriter.CreateTimeLog); otherwise it only flushes.
func (e *TimeLogEncoder) Close() error {
	err := e.Flush()
	if e.closer != nil {
		err = errors.Join(err, e.closer.Close())
		e.closer = nil
	}
	return err
}

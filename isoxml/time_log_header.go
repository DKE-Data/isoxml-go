package isoxml

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// ErrInvalidTimeLogHeader is returned when a TLG header cannot describe the
// layout of its binary records.
var ErrInvalidTimeLogHeader = errors.New("invalid time log header")

// PositionField is a set of the position values a time log record holds,
// one bit per attribute of the header's PTN element.
type PositionField uint16

const (
	PositionFieldNorth      PositionField = 1 << iota // PTN A: latitude in degrees
	PositionFieldEast                                 // PTN B: longitude in degrees
	PositionFieldUp                                   // PTN C: altitude in millimetres
	PositionFieldStatus                               // PTN D: GNSS method code (see PositionStatus)
	PositionFieldPDOP                                 // PTN E
	PositionFieldHDOP                                 // PTN F
	PositionFieldSatellites                           // PTN G: number of satellites
	PositionFieldGPSUTCTime                           // PTN H: milliseconds since midnight UTC
	PositionFieldGPSUTCDate                           // PTN I: days since 1980-01-01
)

// Has reports whether every field of g is in f.
func (f PositionField) Has(g PositionField) bool {
	return f&g == g
}

// positionLayout lists the PTN attributes in the order of their binary
// fields, with the size of each field in bytes.
var positionLayout = [...]struct {
	attr  string
	field PositionField
	size  int
}{
	{"A", PositionFieldNorth, 4},
	{"B", PositionFieldEast, 4},
	{"C", PositionFieldUp, 4},
	{"D", PositionFieldStatus, 1},
	{"E", PositionFieldPDOP, 2},
	{"F", PositionFieldHDOP, 2},
	{"G", PositionFieldSatellites, 1},
	{"H", PositionFieldGPSUTCTime, 4},
	{"I", PositionFieldGPSUTCDate, 2},
}

// TimeLogPosition is the position of a time log record. Fields tells which
// values are set; the others are zero.
type TimeLogPosition struct {
	Fields PositionField
	// North and East are WGS84 degrees, stored in the binary file as
	// int32 multiples of 1e-7.
	North float64
	East  float64
	// Up is the altitude in millimetres.
	Up     int32
	Status uint8
	// PDOP and HDOP are stored in the binary file as int16 multiples of 0.1.
	PDOP       float32
	HDOP       float32
	Satellites uint8
	// GPSUTCTime is milliseconds since midnight UTC.
	GPSUTCTime uint32
	// GPSUTCDate is days since 1980-01-01.
	GPSUTCDate uint16
}

// TimeLogHeader is the XML header of a binary time log (the TIM template in
// TLGnnnnn.XML). It defines the layout of the records in TLGnnnnn.BIN.
//
// In a header, a PTN attribute that is present with an empty value means
// the value is stored in every record; a present attribute with a value
// fixes it for every record; an absent attribute means the records have no
// such value. Ordinary unmarshalling into Position loses this distinction,
// so the header is parsed on its own.
type TimeLogHeader struct {
	// Type is the TIM type, usually TimeTypeEffective.
	Type TimeType
	// Logged are the position values stored in every record, in the order
	// of positionLayout.
	Logged PositionField
	// Fixed holds the position values the header fixes for every record;
	// Fixed.Fields tells which.
	Fixed TimeLogPosition
	// DataLogValues are the DLV columns. A record value with index i
	// belongs to DataLogValues[i].
	DataLogValues []*DataLogValue
	// DDIs holds the parsed ProcessDataDDI of each DLV, by index.
	DDIs []uint16
}

type timeLogHeaderXML struct {
	XMLName      xml.Name          `xml:"TIM"`
	Type         TimeType          `xml:"D,attr"`
	Position     []positionAttrXML `xml:"PTN"`
	DataLogValue []*DataLogValue   `xml:"DLV"`
}

type positionAttrXML struct {
	Attrs []xml.Attr `xml:",any,attr"`
}

// ParseTimeLogHeader reads a TLG header (TLGnnnnn.XML). It accepts the
// charsets NewXMLDecoder accepts.
func ParseTimeLogHeader(r io.Reader) (*TimeLogHeader, error) {
	var raw timeLogHeaderXML
	if err := NewXMLDecoder(r).Decode(&raw); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTimeLogHeader, err)
	}
	return newTimeLogHeader(&raw)
}

func newTimeLogHeader(raw *timeLogHeaderXML) (*TimeLogHeader, error) {
	h := &TimeLogHeader{Type: raw.Type, DataLogValues: raw.DataLogValue}
	h.DDIs = make([]uint16, len(raw.DataLogValue))
	for i, dlv := range raw.DataLogValue {
		ddi, err := ParseDDI(dlv.ProcessDataDDI)
		if err != nil {
			return nil, fmt.Errorf("%w: DLV %d: %w", ErrInvalidTimeLogHeader, i, err)
		}
		h.DDIs[i] = ddi
	}
	// A TIM has at most one PTN; like IO-Tool, only the first one counts.
	if len(raw.Position) == 0 {
		return h, nil
	}
	for _, a := range raw.Position[0].Attrs {
		if a.Name.Space != "" {
			continue
		}
		field, known := positionFieldOf(a.Name.Local)
		switch {
		case !known && a.Value == "":
			return nil, fmt.Errorf("%w: PTN attribute %q has no binary layout", ErrInvalidTimeLogHeader, a.Name.Local)
		case !known:
			continue
		case a.Value == "":
			h.Logged |= field
		default:
			if err := h.Fixed.set(field, a.Value); err != nil {
				return nil, fmt.Errorf("%w: PTN %s=%q: %w", ErrInvalidTimeLogHeader, a.Name.Local, a.Value, err)
			}
		}
	}
	return h, nil
}

func positionFieldOf(attr string) (PositionField, bool) {
	for _, l := range positionLayout {
		if l.attr == attr {
			return l.field, true
		}
	}
	return 0, false
}

// set parses a value the header fixes for every record.
func (p *TimeLogPosition) set(field PositionField, s string) error {
	var err error
	switch field {
	case PositionFieldNorth:
		p.North, err = strconv.ParseFloat(s, 64)
	case PositionFieldEast:
		p.East, err = strconv.ParseFloat(s, 64)
	case PositionFieldUp:
		var v int64
		v, err = strconv.ParseInt(s, 10, 32)
		p.Up = int32(v)
	case PositionFieldStatus, PositionFieldSatellites:
		var v uint64
		v, err = strconv.ParseUint(s, 10, 8)
		if field == PositionFieldStatus {
			p.Status = uint8(v)
		} else {
			p.Satellites = uint8(v)
		}
	case PositionFieldPDOP, PositionFieldHDOP:
		var v float64
		v, err = strconv.ParseFloat(s, 32)
		if field == PositionFieldPDOP {
			p.PDOP = float32(v)
		} else {
			p.HDOP = float32(v)
		}
	case PositionFieldGPSUTCTime:
		var v uint64
		v, err = strconv.ParseUint(s, 10, 32)
		p.GPSUTCTime = uint32(v)
	case PositionFieldGPSUTCDate:
		var v uint64
		v, err = strconv.ParseUint(s, 10, 16)
		p.GPSUTCDate = uint16(v)
	}
	if err != nil {
		return err
	}
	p.Fields |= field
	return nil
}

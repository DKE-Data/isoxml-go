package isoxml

import (
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math/big"
)

// PointFields is a set of Point attributes. A Point that names a binary
// file (Filename) lists the attributes whose values the file holds, one
// record per point, by giving them an empty value in the XML.
type PointFields uint8

const (
	PointFieldType               PointFields = 1 << iota // A, PointType: 1 byte
	PointFieldNorth                                      // C, PointNorth: signed 8 bytes, 10⁻¹⁶ degrees
	PointFieldEast                                       // D, PointEast: signed 8 bytes, 10⁻¹⁶ degrees
	PointFieldUp                                         // E, PointUp: signed 4 bytes, millimetres
	PointFieldColour                                     // F, PointColour: 1 byte
	PointFieldHorizontalAccuracy                         // H, PointHorizontalAccuracy: unsigned 2 bytes, millimetres
	PointFieldVerticalAccuracy                           // I, PointVerticalAccuracy: unsigned 2 bytes, millimetres
)

// pointFieldOrder is the order of the fields in a record of a binary point
// file, with their XML attribute names and sizes in bytes.
var pointFieldOrder = []struct {
	field PointFields
	attr  string
	size  int
}{
	{PointFieldType, "A", 1},
	{PointFieldNorth, "C", 8},
	{PointFieldEast, "D", 8},
	{PointFieldUp, "E", 4},
	{PointFieldColour, "F", 1},
	{PointFieldHorizontalAccuracy, "H", 2},
	{PointFieldVerticalAccuracy, "I", 2},
}

// ErrInvalidBinaryPoints means that a binary point file does not match the
// Point element that names it.
var ErrInvalidBinaryPoints = errors.New("invalid binary point file")

// UnmarshalXML decodes a PNT element. For a binary point, one with a
// Filename, it also records the attributes with an empty value in
// BinaryFields.
func (p *Point) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	type plain Point
	if err := d.DecodeElement((*plain)(p), &start); err != nil {
		return err
	}
	p.BinaryFields = 0
	if p.Filename == "" {
		return nil
	}
	for _, a := range start.Attr {
		if a.Name.Space != "" || a.Value != "" {
			continue
		}
		for _, f := range pointFieldOrder {
			if f.attr == a.Name.Local {
				p.BinaryFields |= f.field
			}
		}
	}
	return nil
}

// MarshalXML encodes a PNT element. For a binary point, the attributes in
// BinaryFields are written with an empty value, as ISO 11783-10 requires,
// instead of the zero values the struct holds for them.
func (p *Point) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	type plain Point
	if p.Filename == "" || p.BinaryFields == 0 {
		return e.EncodeElement((*plain)(p), start)
	}
	attrs, err := p.binaryPointAttrs()
	if err != nil {
		return err
	}
	start.Attr = attrs
	if err := e.EncodeToken(start); err != nil {
		return err
	}
	return e.EncodeToken(start.End())
}

func (p *Point) binaryPointAttrs() ([]xml.Attr, error) {
	north, err := p.PointNorth.MarshalText()
	if err != nil {
		return nil, err
	}
	east, err := p.PointEast.MarshalText()
	if err != nil {
		return nil, err
	}
	horizontal, err := p.PointHorizontalAccuracy.MarshalText()
	if err != nil {
		return nil, err
	}
	vertical, err := p.PointVerticalAccuracy.MarshalText()
	if err != nil {
		return nil, err
	}
	var attrs []xml.Attr
	// add writes an attribute; omitted attributes are left out unless the
	// binary file holds them.
	add := func(name, value string, field PointFields, omitted bool) {
		switch {
		case field != 0 && p.BinaryFields&field != 0:
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: name}})
		case !omitted:
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: name}, Value: value})
		}
	}
	add("A", string(p.PointType), PointFieldType, false)
	add("B", p.PointDesignator, 0, p.PointDesignator == "")
	add("C", string(north), PointFieldNorth, false)
	add("D", string(east), PointFieldEast, false)
	add("E", fmt.Sprint(p.PointUp), PointFieldUp, p.PointUp == 0)
	add("F", fmt.Sprint(p.PointColour), PointFieldColour, p.PointColour == 0)
	add("G", p.PointId, 0, p.PointId == "")
	add("H", string(horizontal), PointFieldHorizontalAccuracy, p.PointHorizontalAccuracy == 0)
	add("I", string(vertical), PointFieldVerticalAccuracy, p.PointVerticalAccuracy == 0)
	add("J", p.Filename, 0, false)
	add("K", fmt.Sprint(p.Filelength), 0, p.Filelength == 0)
	return attrs, nil
}

// DecodeBinaryPoints decodes the binary point file that p names, read from
// r. Each record holds the fields in p.BinaryFields, in the order of the
// PointField constants, little-endian; the other attributes come from p.
// The file must hold whole records only.
func DecodeBinaryPoints(p *Point, r io.Reader) ([]PointGeometry, error) {
	recordSize := 0
	for _, f := range pointFieldOrder {
		if p.BinaryFields&f.field != 0 {
			recordSize += f.size
		}
	}
	if recordSize == 0 {
		return nil, fmt.Errorf("%w: %s: the PNT element gives no attribute an empty value", ErrInvalidBinaryPoints, p.Filename)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrReadingFile, p.Filename, err)
	}
	if len(data)%recordSize != 0 {
		return nil, fmt.Errorf("%w: %s: %d bytes is not a whole number of %d-byte records",
			ErrInvalidBinaryPoints, p.Filename, len(data), recordSize)
	}
	points := make([]PointGeometry, 0, len(data)/recordSize)
	for len(data) > 0 {
		g := pointGeometry(p)
		data = g.decodeRecord(p.BinaryFields, data)
		points = append(points, g)
	}
	return points, nil
}

// binaryPointScale is the number of fraction digits of a binary point's
// coordinates.
const (
	binaryPointScale = 16
	decimalBase      = 10
)

const millimetresPerMetre = 1000

// decodeRecord overwrites the fields of one record and returns the rest of
// data.
func (g *PointGeometry) decodeRecord(fields PointFields, data []byte) []byte {
	le := binary.LittleEndian
	for _, f := range pointFieldOrder {
		if fields&f.field == 0 {
			continue
		}
		b := data[:f.size]
		data = data[f.size:]
		switch f.field {
		case PointFieldType:
			g.Type = PointType(fmt.Sprint(b[0]))
		case PointFieldNorth:
			g.North = fixedPoint(int64(le.Uint64(b))) //nolint:gosec // two's complement reinterpretation of a signed field
		case PointFieldEast:
			g.East = fixedPoint(int64(le.Uint64(b))) //nolint:gosec // two's complement reinterpretation of a signed field
		case PointFieldUp:
			g.Up = int64(int32(le.Uint32(b))) //nolint:gosec // two's complement reinterpretation of a signed field
		case PointFieldColour:
			g.Colour = b[0]
		case PointFieldHorizontalAccuracy:
			g.HorizontalAccuracy = float64(le.Uint16(b)) / millimetresPerMetre
		case PointFieldVerticalAccuracy:
			g.VerticalAccuracy = float64(le.Uint16(b)) / millimetresPerMetre
		}
	}
	return data
}

// fixedPoint converts v·10⁻¹⁶ to the nearest float64, as Java's
// BigDecimal.valueOf(v).movePointLeft(16).doubleValue() does.
func fixedPoint(v int64) float64 {
	f, _ := new(big.Rat).SetFrac(big.NewInt(v), binaryPointDivisor).Float64()
	return f
}

var binaryPointDivisor = new(big.Int).Exp(big.NewInt(decimalBase), big.NewInt(binaryPointScale), nil)

package isoxml

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

var (
	// ErrBinaryPoints means that a geometry contains a binary point (a PNT
	// with a Filename) and no BinaryPointReader was given to expand it.
	ErrBinaryPoints = errors.New("geometry contains binary points and no reader for them")
	// ErrInvalidGeometry means that a polygon, line string or ring cannot
	// form a valid geometry.
	ErrInvalidGeometry = errors.New("invalid geometry")
)

// Coordinate is a WGS84 position in decimal degrees. East is the longitude
// (x) and North the latitude (y).
type Coordinate struct {
	East  float64
	North float64
}

// Ring is a closed polygon ring: its last coordinate equals its first.
// Orientation is that of the east/north plane seen from above, so a
// counter-clockwise ring has a positive SignedArea.
type Ring []Coordinate

// SignedArea returns the shoelace area of the ring in square degrees,
// including the edge from the last coordinate back to the first: positive
// for a counter-clockwise ring, negative for a clockwise one, and zero for
// a ring without area.
func (r Ring) SignedArea() float64 {
	var sum float64
	for i := range r {
		a, b := r[i], r[(i+1)%len(r)]
		sum += a.East*b.North - b.East*a.North
	}
	return sum / 2
}

// IsCounterClockwise reports whether the ring turns counter-clockwise.
func (r Ring) IsCounterClockwise() bool {
	return r.SignedArea() > 0
}

// Closed returns a copy of the ring whose last coordinate equals its first.
func (r Ring) Closed() Ring {
	c := slices.Clone(r)
	if len(c) > 0 && c[0] != c[len(c)-1] {
		c = append(c, c[0])
	}
	return c
}

// CounterClockwise returns a closed copy of the ring that turns
// counter-clockwise, as GeoJSON (RFC 7946) and OGC simple features require
// for exterior rings. A clockwise ring is reversed.
func (r Ring) CounterClockwise() Ring {
	return r.oriented(true)
}

// Clockwise returns a closed copy of the ring that turns clockwise, as
// GeoJSON requires for holes and ESRI shapefiles for exterior rings. A
// counter-clockwise ring is reversed.
func (r Ring) Clockwise() Ring {
	return r.oriented(false)
}

func (r Ring) oriented(counterClockwise bool) Ring {
	c := r.Closed()
	if area := c.SignedArea(); area != 0 && (area > 0) != counterClockwise {
		slices.Reverse(c)
	}
	return c
}

// Validate checks that the ring can bound an area: its coordinates are
// finite, at least three of them are distinct, and its area is not zero.
// The error wraps ErrInvalidGeometry.
func (r Ring) Validate() error {
	distinct := map[Coordinate]bool{}
	for _, c := range r {
		if math.IsNaN(c.East) || math.IsInf(c.East, 0) || math.IsNaN(c.North) || math.IsInf(c.North, 0) {
			return fmt.Errorf("%w: ring has a coordinate that is not finite", ErrInvalidGeometry)
		}
		distinct[c] = true
	}
	if len(distinct) < 3 {
		return fmt.Errorf("%w: ring has %d distinct coordinates, needs at least 3", ErrInvalidGeometry, len(distinct))
	}
	if r.SignedArea() == 0 {
		return fmt.Errorf("%w: ring has no area", ErrInvalidGeometry)
	}
	return nil
}

// BinaryPointReader expands a binary point, a PNT that names a binary file
// of points, into the points of that file. *TaskDataSet implements it.
type BinaryPointReader interface {
	ReadBinaryPoints(p *Point) ([]PointGeometry, error)
}

// PointGeometry is a point with its attributes converted to Go types.
type PointGeometry struct {
	Type       PointType
	Designator string
	Id         string
	North      float64
	East       float64
	// Up is the altitude in millimetres, zero when not stated: like
	// Point.PointUp, it cannot tell a stated 0 from a missing value.
	Up     int64
	Colour uint8
	// HorizontalAccuracy and VerticalAccuracy are in metres, zero when not
	// stated.
	HorizontalAccuracy float64
	VerticalAccuracy   float64
	// Point is the element the point comes from. Several points share it
	// when it names a binary file.
	Point *Point
}

// Coordinate returns the position of the point.
func (g *PointGeometry) Coordinate() Coordinate {
	return Coordinate{East: g.East, North: g.North}
}

func pointGeometry(p *Point) PointGeometry {
	return PointGeometry{
		Type:               p.PointType,
		Designator:         p.PointDesignator,
		Id:                 p.PointId,
		North:              float64(p.PointNorth),
		East:               float64(p.PointEast),
		Up:                 p.PointUp,
		Colour:             p.PointColour,
		HorizontalAccuracy: float64(p.PointHorizontalAccuracy),
		VerticalAccuracy:   float64(p.PointVerticalAccuracy),
		Point:              p,
	}
}

// Geometry returns the points of the element: one point, or for a binary
// point every point of its file, read through bin. With a nil bin, a binary
// point fails with ErrBinaryPoints.
func (p *Point) Geometry(bin BinaryPointReader) ([]PointGeometry, error) {
	if p.Filename == "" {
		return []PointGeometry{pointGeometry(p)}, nil
	}
	if bin == nil {
		return nil, fmt.Errorf("%w: %s", ErrBinaryPoints, p.Filename)
	}
	return bin.ReadBinaryPoints(p)
}

// LineStringGeometry is a line string with its attributes converted to Go
// types and its points, binary points expanded, in file order.
type LineStringGeometry struct {
	Type       LineStringType
	Designator string
	Id         string
	// Width and Length are in millimetres, zero when not stated.
	Width      uint64
	Length     uint64
	Colour     uint8
	Points     []PointGeometry
	LineString *LineString
}

// Coordinates returns the positions of the points, leaving out a point
// that repeats the position of the one before it.
func (g *LineStringGeometry) Coordinates() []Coordinate {
	coords := make([]Coordinate, 0, len(g.Points))
	for i := range g.Points {
		c := g.Points[i].Coordinate()
		if len(coords) == 0 || coords[len(coords)-1] != c {
			coords = append(coords, c)
		}
	}
	return coords
}

// Geometry converts the line string. Binary points are read through bin;
// see Point.Geometry.
func (l *LineString) Geometry(bin BinaryPointReader) (LineStringGeometry, error) {
	g := LineStringGeometry{
		Type:       l.LinestringType,
		Designator: l.LinestringDesignator,
		Id:         l.LinestringId,
		Width:      l.LinestringWidth,
		Length:     l.LinestringLength,
		Colour:     l.LinestringColour,
		LineString: l,
	}
	for _, p := range l.Points {
		points, err := p.Geometry(bin)
		if err != nil {
			return LineStringGeometry{}, err
		}
		g.Points = append(g.Points, points...)
	}
	return g, nil
}

// PolygonGeometry is a polygon with its attributes converted to Go types
// and its rings closed and oriented: exterior rings counter-clockwise and
// holes clockwise, as GeoJSON (RFC 7946) and OGC simple features require.
// Use Ring.Clockwise and Ring.CounterClockwise for other conventions.
type PolygonGeometry struct {
	Type       PolygonType
	Designator string
	Id         string
	// Area is the area the file states, in square metres, zero when not
	// stated. It is not computed.
	Area   uint64
	Colour uint8
	// Exteriors are the rings of the line strings of type 1 (polygon
	// exterior). ISO 11783-10 allows one; files with several exist.
	Exteriors []Ring
	// Interiors are the holes, from the line strings of type 2 (polygon
	// interior). They are not matched to an exterior ring.
	Interiors []Ring
	// Skipped are the line strings that are not part of the geometry,
	// because their type is neither exterior nor interior, their binary
	// point file cannot be read, or their ring is invalid.
	Skipped []*RingError
	Polygon *Polygon
}

// RingError reports a line string of a polygon that is not part of its
// geometry.
type RingError struct {
	// Index is the position of the line string in Polygon.LineString.
	Index      int
	LineString *LineString
	Err        error
}

func (e *RingError) Error() string {
	return fmt.Sprintf("line string %d: %v", e.Index, e.Err)
}

func (e *RingError) Unwrap() error {
	return e.Err
}

// Geometry converts the polygon, as IO-Tool does for its map and exports.
// Line strings of type 1 become exterior rings and those of type 2 holes;
// other line strings, and rings that fail Ring.Validate, are left out and
// listed in Skipped, as are line strings whose binary point file cannot be
// read or decoded (IO-Tool drops only the points of that file). Every ring
// keeps the points of the file, is closed
// when its last point differs from its first, and is oriented by reversing
// it when needed. A polygon without a valid exterior ring fails
// with an error wrapping ErrInvalidGeometry. Binary points are read through
// bin; see Point.Geometry.
func (p *Polygon) Geometry(bin BinaryPointReader) (PolygonGeometry, error) {
	g := PolygonGeometry{
		Type:       p.PolygonType,
		Designator: p.PolygonDesignator,
		Id:         p.PolygonId,
		Area:       p.PolygonArea,
		Colour:     p.PolygonColour,
		Polygon:    p,
	}
	for i, lsg := range p.LineString {
		if lsg.LinestringType != LineStringTypePolygonExterior && lsg.LinestringType != LineStringTypePolygonInterior {
			g.Skipped = append(g.Skipped, &RingError{Index: i, LineString: lsg,
				Err: fmt.Errorf("%w: line string type %q is not a polygon ring", ErrInvalidGeometry, lsg.LinestringType)})
			continue
		}
		line, err := lsg.Geometry(bin)
		if errors.Is(err, ErrBinaryPoints) {
			return PolygonGeometry{}, err
		}
		if err != nil {
			g.Skipped = append(g.Skipped, &RingError{Index: i, LineString: lsg, Err: err})
			continue
		}
		ring := make(Ring, len(line.Points))
		for j := range line.Points {
			ring[j] = line.Points[j].Coordinate()
		}
		if err := ring.Validate(); err != nil {
			g.Skipped = append(g.Skipped, &RingError{Index: i, LineString: lsg, Err: err})
			continue
		}
		if lsg.LinestringType == LineStringTypePolygonExterior {
			g.Exteriors = append(g.Exteriors, ring.CounterClockwise())
		} else {
			g.Interiors = append(g.Interiors, ring.Clockwise())
		}
	}
	if len(g.Exteriors) == 0 {
		return PolygonGeometry{}, fmt.Errorf("%w: polygon %q has no valid exterior ring", ErrInvalidGeometry, p.PolygonDesignator)
	}
	return g, nil
}

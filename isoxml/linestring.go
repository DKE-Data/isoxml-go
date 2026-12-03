package isoxml

type LineString struct {
	LinestringType       LineStringType `xml:"A,attr"`
	LinestringDesignator string         `xml:"B,attr,omitempty"`
	LinestringWidth      uint64         `xml:"C,attr,omitempty"`
	LinestringLength     uint64         `xml:"D,attr,omitempty"`
	LinestringColour     uint8          `xml:"E,attr,omitempty"`
	LinestringId         string         `xml:"F,attr,omitempty"`
	Points               []*Point       `xml:"PNT"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// LineStringType classifies a LineString's role. ISO 11783-10:2015 §D.33.
type LineStringType string

const (
	LineStringTypePolygonExterior LineStringType = "1" // outer ring of a Polygon
	LineStringTypePolygonInterior LineStringType = "2" // inner ring (hole) of a Polygon
	LineStringTypeTramLine        LineStringType = "3" // controlled-traffic / skip-row tramline path
	LineStringTypeSamplingRoute   LineStringType = "4" // soil/crop sampling route
	LineStringTypeGuidancePattern LineStringType = "5" // guidance line geometry; LineStringWidth carries the swathe width
	LineStringTypeDrainage        LineStringType = "6" // tile/surface drainage line
	LineStringTypeFence           LineStringType = "7"
	LineStringTypeFlag            LineStringType = "8" // flag annotation; LinestringDesignator surfaces as an operator message along the line
	LineStringTypeObstacle        LineStringType = "9" // v4+ — generic obstacle to warn the operator
)

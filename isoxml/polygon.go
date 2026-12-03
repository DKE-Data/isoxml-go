package isoxml

type Polygon struct {
	PolygonType       PolygonType   `xml:"A,attr"`
	PolygonDesignator string        `xml:"B,attr,omitempty"`
	PolygonArea       uint64        `xml:"C,attr,omitempty"`
	PolygonColour     uint8         `xml:"D,attr,omitempty"`
	PolygonId         string        `xml:"E,attr,omitempty"`
	LineString        []*LineString `xml:"LSG"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// PolygonType classifies a Polygon. ISO 11783-10:2015 §D.39.
type PolygonType string

const (
	PolygonTypePartfieldBoundary PolygonType = "1"  // outer boundary of the field
	PolygonTypeTreatmentZone     PolygonType = "2"  // a TreatmentZone's geometry (rate / setpoint area)
	PolygonTypeWaterSurface      PolygonType = "3"  // pond, ditch, etc.
	PolygonTypeBuilding          PolygonType = "4"  // structure inside the field
	PolygonTypeRoad              PolygonType = "5"  // road crossing or bordering the field
	PolygonTypeObstacle          PolygonType = "6"  // areal obstacle to avoid
	PolygonTypeFlag              PolygonType = "7"  // operator-visible annotation; PolygonDesignator surfaces as a message
	PolygonTypeOther             PolygonType = "8"  // unclassified
	PolygonTypeMainfield         PolygonType = "9"  // v4+ — productive area = boundary minus obstacles, water, headland
	PolygonTypeHeadland          PolygonType = "10" // v4+ — turning area, often planted in another direction
	PolygonTypeBufferZone        PolygonType = "11" // v4+ — area treated differently due to environmental regulation (e.g. PPP buffer)
	PolygonTypeWindbreak         PolygonType = "12" // v4+ — surrounding belt that reduces wind on the field
)

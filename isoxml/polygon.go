package isoxml

type Polygon struct {
	PolygonType       string        `xml:"A,attr"`
	PolygonDesignator string        `xml:"B,attr,omitempty"`
	PolygonArea       uint64        `xml:"C,attr,omitempty"`
	PolygonColour     uint8         `xml:"D,attr,omitempty"`
	LineString        []*LineString `xml:"LSG"`
}

package isoxml

type Point struct {
	PointType       string  `xml:"A,attr"`
	PointDesignator string  `xml:"B,attr,omitempty"`
	PointNorth      float64 `xml:"C,attr"`
	PointEast       float64 `xml:"D,attr"`
	PointUp         int64   `xml:"E,attr,omitempty"`
	PointColour     uint8   `xml:"F,attr,omitempty"`
}

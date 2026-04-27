package isoxml

type LineString struct {
	LinestringType       string   `xml:"A,attr"`
	LinestringDesignator string   `xml:"B,attr,omitempty"`
	LinestringWidth      uint64   `xml:"C,attr,omitempty"`
	LinestringLength     uint64   `xml:"D,attr,omitempty"`
	LinestringColour     uint8    `xml:"E,attr,omitempty"`
	Points               []*Point `xml:"PNT"`
}

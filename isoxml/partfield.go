package isoxml

type Partfield struct {
	PartfieldId         string           `xml:"A,attr"`
	PartfieldCode       string           `xml:"B,attr,omitempty"`
	PartfieldDesignator string           `xml:"C,attr"`
	PartfieldArea       uint64           `xml:"D,attr"`
	CustomerIdRef       string           `xml:"E,attr,omitempty"`
	FarmIdRef           string           `xml:"F,attr,omitempty"`
	CropTypeIdRef       string           `xml:"G,attr,omitempty"`
	CropVarietyIdRef    string           `xml:"H,attr,omitempty"`
	FieldIdRef          string           `xml:"I,attr,omitempty"`
	Polygon             []*Polygon       `xml:"PLN,omitempty"`
	LineString          []*LineString    `xml:"LSG,omitempty"`
	Point               []*Point         `xml:"PNT,omitempty"`
	GuidanceGroup       []*GuidanceGroup `xml:"GGP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

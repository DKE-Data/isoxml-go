package isoxml

// ColourLegend describes a colour legend for presenting grid-map values in
// different colours; it contains one or more ColourRange entries and an
// optional DefaultColour used when a value falls outside every range.
type ColourLegend struct {
	ColourLegendId string         `xml:"A,attr"`
	DefaultColour  uint8          `xml:"B,attr,omitempty"`
	ColourRange    []*ColourRange `xml:"CRG"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

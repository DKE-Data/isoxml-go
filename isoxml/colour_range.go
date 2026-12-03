package isoxml

// ColourRange specifies the colour to use for values falling within a given
// inclusive numeric range on a grid map; a ColourLegend contains one or more
// of these to present different value ranges in different colours.
type ColourRange struct {
	MinimumValue int64 `xml:"A,attr"`
	MaximumValue int64 `xml:"B,attr"`
	Colour       uint8 `xml:"C,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

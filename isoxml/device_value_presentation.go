package isoxml

// DeviceValuePresentation specifies how an integer value produced by a
// ProcessDataVariable within a single Device is presented: the raw integer is
// offset, scaled, rounded to a fixed number of decimals, and optionally
// labelled with a unit designator (presented value = (integer + Offset) *
// Scale, rounded to NumberOfDecimals). DeviceValuePresentation entries live in
// the enclosing Device's flat object-pool namespace alongside DeviceProcessData
// and DeviceProperty, and are referenced from those by
// DeviceValuePresentationObjectId.
type DeviceValuePresentation struct {
	DeviceValuePresentationObjectId uint16  `xml:"A,attr"`
	Offset                          int64   `xml:"B,attr"`
	Scale                           Decimal `xml:"C,attr"`
	NumberOfDecimals                uint8   `xml:"D,attr"`
	UnitDesignator                  string  `xml:"E,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

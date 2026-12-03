package isoxml

// DeviceProperty describes a property of a DeviceElement by means of a DDI
// reference and an integer value; DeviceProperty entries live in the enclosing
// Device's flat object-pool namespace alongside DeviceProcessData and
// DeviceValuePresentation, are referenced by DeviceElements via
// DeviceObjectReference, and may optionally point at a DeviceValuePresentation
// for display.
type DeviceProperty struct {
	DevicePropertyObjectId          uint16 `xml:"A,attr"`
	DevicePropertyDDI               string `xml:"B,attr"`
	DevicePropertyValue             int64  `xml:"C,attr"`
	DevicePropertyDesignator        string `xml:"D,attr,omitempty"`
	DeviceValuePresentationObjectId uint16 `xml:"E,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

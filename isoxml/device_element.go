package isoxml

// DeviceElement describes a functional or physical element of a Device (one of
// seven types: device, function, bin, section, unit, connector, navigation);
// DeviceElements form a hierarchy via ParentObjectId (pointing either at the
// parent DeviceElement's ObjectId or at 0 for the Device itself) and carry an
// optional list of DeviceObjectReferences into the Device's flat DPD/DPT/DVP
// object-pool namespace.
type DeviceElement struct {
	DeviceElementId         string                   `xml:"A,attr"`
	DeviceElementObjectId   uint16                   `xml:"B,attr"`
	DeviceElementType       DeviceElementType        `xml:"C,attr"`
	DeviceElementDesignator string                   `xml:"D,attr,omitempty"`
	DeviceElementNumber     uint16                   `xml:"E,attr"`
	ParentObjectId          uint16                   `xml:"F,attr"`
	DeviceObjectReference   []*DeviceObjectReference `xml:"DOR,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// DeviceElementType selects the role a DeviceElement plays inside its Device's
// hierarchy. ISO 11783-10:2015 §D.21 (definitions in Annex A.3).
type DeviceElementType string

const (
	DeviceElementTypeDevice     DeviceElementType = "1" // root element of the descriptor (the machine itself); ParentObjectId=0
	DeviceElementTypeFunction   DeviceElementType = "2" // a complete operation/function group (e.g. seeding, spreading)
	DeviceElementTypeBin        DeviceElementType = "3" // product container (tank, hopper)
	DeviceElementTypeSection    DeviceElementType = "4" // individually controllable boom/row section
	DeviceElementTypeUnit       DeviceElementType = "5" // smaller controllable unit beneath a Section (e.g. single nozzle / row unit)
	DeviceElementTypeConnector  DeviceElementType = "6" // physical attach point used by the Connection element to relate two devices
	DeviceElementTypeNavigation DeviceElementType = "7" // navigation reference point of the device (used to position other elements)
)

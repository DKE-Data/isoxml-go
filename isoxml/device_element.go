package isoxml

// DeviceElement describes a functional or physical element of a Device (one of
// seven types: device, function, bin, section, unit, connector, navigation);
// DeviceElements form a hierarchy via ParentObjectId (pointing either at the
// parent DeviceElement's ObjectId or at 0 for the Device itself) and carry an
// optional list of DeviceObjectReferences into the Device's flat DPD/DPT/DVP
// object-pool namespace.
type DeviceElement struct {
	DeviceElementId         string `xml:"A,attr"`
	DeviceElementObjectId   uint16 `xml:"B,attr"`
	DeviceElementType       string `xml:"C,attr"`
	DeviceElementDesignator string `xml:"D,attr,omitempty"`
	DeviceElementNumber     uint16 `xml:"E,attr"`
	ParentObjectId          uint16 `xml:"F,attr"`
	DeviceObjectReference   []*DeviceObjectReference `xml:"DOR,omitempty"`
}

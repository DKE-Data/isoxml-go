package isoxml

// DeviceProcessData describes a ProcessDataVariable DDI supported by the
// DeviceElements that reference this entry from the enclosing Device's flat
// object-pool namespace, carrying a property bitfield (default-set / settable /
// control-source, mutually exclusive), a supported-trigger-methods bitfield
// (time / distance / threshold / on-change / total), and optional designator
// and DeviceValuePresentation reference.
type DeviceProcessData struct {
	DeviceProcessDataObjectId       uint16 `xml:"A,attr"`
	DeviceProcessDataDDI            string `xml:"B,attr"`
	DeviceProcessDataProperty       uint8  `xml:"C,attr"`
	DeviceProcessDataTriggerMethods uint8  `xml:"D,attr"`
	DeviceProcessDataDesignator     string `xml:"E,attr,omitempty"`
	DeviceValuePresentationObjectId uint16 `xml:"F,attr,omitempty"`
}

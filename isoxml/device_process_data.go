package isoxml

// DeviceProcessData describes a ProcessDataVariable DDI supported by the
// DeviceElements that reference this entry from the enclosing Device's flat
// object-pool namespace, carrying a property bitfield (default-set / settable /
// control-source, mutually exclusive), a supported-trigger-methods bitfield
// (time / distance / threshold / on-change / total), and optional designator
// and DeviceValuePresentation reference.
type DeviceProcessData struct {
	DeviceProcessDataObjectId       uint16                          `xml:"A,attr"`
	DeviceProcessDataDDI            string                          `xml:"B,attr"`
	DeviceProcessDataProperty       DeviceProcessDataProperty       `xml:"C,attr"`
	DeviceProcessDataTriggerMethods DeviceProcessDataTriggerMethods `xml:"D,attr"`
	DeviceProcessDataDesignator     string                          `xml:"E,attr,omitempty"`
	DeviceValuePresentationObjectId uint16                          `xml:"F,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// DeviceProcessDataProperty is a bit-flag (0–7) describing a ProcessDataVariable's
// behaviour. ISO 11783-10:2015 §D.23. Settable and ControlSource are mutually
// exclusive.
type DeviceProcessDataProperty uint8

const (
	DeviceProcessDataPropertyDefaultSet DeviceProcessDataProperty = 1 // include this DDI in the default working set the TC should subscribe to
	DeviceProcessDataPropertySettable   DeviceProcessDataProperty = 2 // the TC may write a setpoint to this DDI (e.g. prescription rate)
	// v4+ — this element acts as a peer-control source supplying setpoints to another CF
	DeviceProcessDataPropertyControlSource DeviceProcessDataProperty = 4
)

// DeviceProcessDataTriggerMethods is a bit-flag (0–31) listing which TC log
// trigger methods this DDI supports. ISO 11783-10:2015 §D.23. The same bit
// values are reused by DataLogTrigger.DataLogMethod (§D.17) — picking a
// method there must intersect this set.
type DeviceProcessDataTriggerMethods uint8

const (
	DeviceProcessDataTriggerTimeInterval     DeviceProcessDataTriggerMethods = 1  // sample every N milliseconds
	DeviceProcessDataTriggerDistanceInterval DeviceProcessDataTriggerMethods = 2  // sample every N millimetres travelled
	DeviceProcessDataTriggerThresholdLimits  DeviceProcessDataTriggerMethods = 4  // gate logging on min/max value range
	DeviceProcessDataTriggerOnChange         DeviceProcessDataTriggerMethods = 8  // log only when value changes by ≥ threshold
	DeviceProcessDataTriggerTotal            DeviceProcessDataTriggerMethods = 16 // running total — value reported once per Time element
)

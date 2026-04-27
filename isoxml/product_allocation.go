package isoxml

// ProductAllocation allocates a single Product to a task, optionally scoped to
// a DeviceElement and pinned to a time/position by an embedded AllocationStamp.
// The transferred or remaining quantity is given by the QuantityDDI (hex, per
// ISO 11783-11) / QuantityValue pair, with TransferMode distinguishing
// filling (1), emptying (2), and remainder (3) allocations.
type ProductAllocation struct {
	ProductIdRef          string           `xml:"A,attr"`
	QuantityDDI           string           `xml:"B,attr,omitempty"`
	QuantityValue         int64            `xml:"C,attr,omitempty"`
	TransferMode          string           `xml:"D,attr,omitempty"`
	DeviceElementIdRef    string           `xml:"E,attr,omitempty"`
	ValuePresentationIdRef string          `xml:"F,attr,omitempty"`
	ASP                   *AllocationStamp `xml:"ASP,omitempty"`
}

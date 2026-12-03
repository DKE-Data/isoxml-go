package isoxml

// ProductAllocation allocates a single Product to a task, optionally scoped to
// a DeviceElement and pinned to a time/position by an embedded AllocationStamp.
// The transferred or remaining quantity is given by the QuantityDDI (hex, per
// ISO 11783-11) / QuantityValue pair, with TransferMode distinguishing
// filling, emptying, and remainder allocations (see TransferMode).
type ProductAllocation struct {
	ProductIdRef           string           `xml:"A,attr"`
	QuantityDDI            string           `xml:"B,attr,omitempty"`
	QuantityValue          int64            `xml:"C,attr,omitempty"`
	TransferMode           TransferMode     `xml:"D,attr,omitempty"`
	DeviceElementIdRef     string           `xml:"E,attr,omitempty"`
	ValuePresentationIdRef string           `xml:"F,attr,omitempty"`
	AllocationStamp        *AllocationStamp `xml:"ASP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// TransferMode distinguishes the three kinds of bin-quantity allocation.
// ISO 11783-10:2015 §D.43. Filling and Emptying carry transferred quantities
// (going in / out of the bin); Remainder carries the absolute quantity left
// in the bin at that timestamp. With no Remainder PAN at task start, the
// FMIS assumes the bin started empty; same at task end.
type TransferMode string

const (
	TransferModeFilling   TransferMode = "1" // QuantityValue = amount loaded into the bin
	TransferModeEmptying  TransferMode = "2" // QuantityValue = amount removed from the bin
	TransferModeRemainder TransferMode = "3" // v4+ — QuantityValue = absolute amount currently in the bin
)

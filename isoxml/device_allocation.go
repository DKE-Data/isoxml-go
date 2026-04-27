package isoxml

// DeviceAllocation records which device(s) a task was planned for or actually
// processed with: a required 8-byte ClientNAME value, an optional ClientNAME
// bit-mask allowing a range of NAME values, an optional reference to a specific
// Device, and an optional AllocationStamp pinning the allocation in time.
type DeviceAllocation struct {
	ClientNAMEValue string           `xml:"A,attr"`
	ClientNAMEMask  string           `xml:"B,attr,omitempty"`
	DeviceIdRef     string           `xml:"C,attr,omitempty"`
	ASP             *AllocationStamp `xml:"ASP,omitempty"`
}

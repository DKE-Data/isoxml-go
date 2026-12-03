package isoxml

// Connection specifies how two devices are linked within a task by referencing
// the two "connector" DeviceElements (one per device) whose relative positions
// let the TC compute device geometry.
type Connection struct {
	DeviceIdRef0        string `xml:"A,attr"`
	DeviceElementIdRef0 string `xml:"B,attr"`
	DeviceIdRef1        string `xml:"C,attr"`
	DeviceElementIdRef1 string `xml:"D,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

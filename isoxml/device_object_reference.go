package isoxml

// DeviceObjectReference links a DeviceElement to a DeviceProcessData or
// DeviceProperty object in the Device's flat object-pool namespace, via a
// single ObjectId that is unique inside the device descriptor.
type DeviceObjectReference struct {
	DeviceObjectId uint16 `xml:"A,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

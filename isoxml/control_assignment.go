package isoxml

// ControlAssignment (CAT) records that a process data value of one device
// element (the source) controls a device element of another working set (the
// user), for example a peer control assignment between a sprayer and a
// tractor. ISO 11783-10:2015 Annex D. Added in version 4.
type ControlAssignment struct {
	SourceClientNAME           string           `xml:"A,attr"`
	UserClientNAME             string           `xml:"B,attr"`
	SourceDeviceStructureLabel string           `xml:"C,attr"`
	UserDeviceStructureLabel   string           `xml:"D,attr"`
	SourceDeviceElementNumber  uint16           `xml:"E,attr"`
	UserDeviceElementNumber    uint16           `xml:"F,attr"`
	ProcessDataDDI             string           `xml:"G,attr"`
	AllocationStamp            *AllocationStamp `xml:"ASP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// SourceClientNAMEParsed decodes the SourceClientNAME hex string into a NAME.
func (c *ControlAssignment) SourceClientNAMEParsed() (NAME, error) {
	return ParseNAME(c.SourceClientNAME)
}

// UserClientNAMEParsed decodes the UserClientNAME hex string into a NAME.
func (c *ControlAssignment) UserClientNAMEParsed() (NAME, error) {
	return ParseNAME(c.UserClientNAME)
}

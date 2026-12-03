package isoxml

// DataLogValue specifies a single value of a single ProcessDataVariable
// (identified by its DDI) supplied by a single DeviceElement; its position
// and time come from the enclosing Time element. When the value is logged
// from a parameter group, ProcessDataDDI is DFFE and DataLogPGN with its
// start/stop bits select the bit range.
type DataLogValue struct {
	ProcessDataDDI     string `xml:"A,attr"`
	ProcessDataValue   int64  `xml:"B,attr"`
	DeviceElementIdRef string `xml:"C,attr"`
	DataLogPGN         uint64 `xml:"D,attr,omitempty"`
	DataLogPGNStartBit uint8  `xml:"E,attr,omitempty"`
	DataLogPGNStopBit  uint8  `xml:"F,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

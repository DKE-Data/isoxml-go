package isoxml

// Device describes a complete device — a machine or sensor system — identified
// by its ISO 11783-5 client NAME and labelled with the hex-binary structure and
// localization labels that identify its device descriptor object pool; each
// Device shall contain at least one DeviceElement and may carry a flat
// namespace of DeviceProcessData, DeviceProperty and DeviceValuePresentation
// objects referenced by object id from its DeviceElements.
type Device struct {
	DeviceId                string                     `xml:"A,attr"`
	DeviceDesignator        string                     `xml:"B,attr,omitempty"`
	DeviceSoftwareVersion   string                     `xml:"C,attr,omitempty"`
	ClientNAME              string                     `xml:"D,attr"`
	DeviceSerialNumber      string                     `xml:"E,attr,omitempty"`
	DeviceStructureLabel    string                     `xml:"F,attr"`
	DeviceLocalizationLabel string                     `xml:"G,attr"`
	DeviceElement           []*DeviceElement           `xml:"DET"`
	DeviceProperty          []*DeviceProperty          `xml:"DPT,omitempty"`
	DeviceProcessData       []*DeviceProcessData       `xml:"DPD,omitempty"`
	DeviceValuePresentation []*DeviceValuePresentation `xml:"DVP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// ClientNAMEParsed decodes the ClientNAME hex string into a structured NAME.
func (d *Device) ClientNAMEParsed() (NAME, error) {
	return ParseNAME(d.ClientNAME)
}

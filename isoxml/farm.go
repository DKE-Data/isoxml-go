package isoxml

type Farm struct {
	FarmId         string `xml:"A,attr"`
	FarmDesignator string `xml:"B,attr"`
	FarmStreet     string `xml:"C,attr,omitempty"`
	FarmPOBox      string `xml:"D,attr,omitempty"`
	FarmPostalCode string `xml:"E,attr,omitempty"`
	FarmCity       string `xml:"F,attr,omitempty"`
	FarmState      string `xml:"G,attr,omitempty"`
	FarmCountry    string `xml:"H,attr,omitempty"`
	CustomerIdRef  string `xml:"I,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

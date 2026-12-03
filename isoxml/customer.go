package isoxml

type Customer struct {
	CustomerId         string `xml:"A,attr"`
	CustomerDesignator string `xml:"B,attr"`
	CustomerFirstName  string `xml:"C,attr,omitempty"`
	CustomerStreet     string `xml:"D,attr,omitempty"`
	CustomerPOBox      string `xml:"E,attr,omitempty"`
	CustomerPostalCode string `xml:"F,attr,omitempty"`
	CustomerCity       string `xml:"G,attr,omitempty"`
	CustomerState      string `xml:"H,attr,omitempty"`
	CustomerCountry    string `xml:"I,attr,omitempty"`
	CustomerPhone      string `xml:"J,attr,omitempty"`
	CustomerMobile     string `xml:"K,attr,omitempty"`
	CustomerFax        string `xml:"L,attr,omitempty"`
	CustomerEMail      string `xml:"M,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

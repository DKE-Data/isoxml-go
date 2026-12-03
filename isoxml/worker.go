package isoxml

type Worker struct {
	WorkerId            string `xml:"A,attr"`
	WorkerLastName      string `xml:"B,attr"`
	WorkerFirstName     string `xml:"C,attr,omitempty"`
	WorkerStreet        string `xml:"D,attr,omitempty"`
	WorkerPOBox         string `xml:"E,attr,omitempty"`
	WorkerPostalCode    string `xml:"F,attr,omitempty"`
	WorkerCity          string `xml:"G,attr,omitempty"`
	WorkerState         string `xml:"H,attr,omitempty"`
	WorkerCountry       string `xml:"I,attr,omitempty"`
	WorkerPhone         string `xml:"J,attr,omitempty"`
	WorkerMobile        string `xml:"K,attr,omitempty"`
	WorkerLicenseNumber string `xml:"L,attr,omitempty"`
	WorkerEmail         string `xml:"M,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

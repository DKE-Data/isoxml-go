package isoxml

type ProcessDataVariable struct {
	ProcessDataDDI              string                 `xml:"A,attr"`
	ProcessDataValue            int64                  `xml:"B,attr"`
	ProductIdRef                string                 `xml:"C,attr,omitempty"`
	DeviceElementIdRef          string                 `xml:"D,attr,omitempty"`
	ValuePresentationIdRef      string                 `xml:"E,attr,omitempty"`
	ActualCulturalPracticeValue int64                  `xml:"F,attr,omitempty"`
	ElementTypeInstanceValue    string                 `xml:"G,attr,omitempty"`
	ProcessDataVariable         []*ProcessDataVariable `xml:"PDV,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

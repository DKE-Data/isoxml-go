package isoxml

type ValuePresentation struct {
	ValuePresentationId string  `xml:"A,attr"`
	Offset              int64   `xml:"B,attr"`
	Scale               Decimal `xml:"C,attr"`
	NumberOfDecimals    uint8   `xml:"D,attr"`
	UnitDesignator      string  `xml:"E,attr,omitempty"`
	ColourLegendIdRef   string  `xml:"F,attr,omitempty"`
}

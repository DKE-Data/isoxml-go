package isoxml

type Product struct {
	ProductId              string `xml:"A,attr"`
	ProductIdDesignator    string `xml:"B,attr"`
	ProductGroupIdRef      string `xml:"C,attr,omitempty"`
	ValuePresentationIdRef string `xml:"D,attr,omitempty"`
	QuantityDDI            string `xml:"E,attr,omitempty"`
	ProductType            string `xml:"F,attr,omitempty"`
	MixtureRecipeQuantity  string `xml:"G,attr,omitempty"`
	DensityMassPerVolume   string `xml:"H,attr,omitempty"`
	DensityMassPerCount    string `xml:"I,attr,omitempty"`
	DensityVolumePerCount  string `xml:"J,attr,omitempty"`
}

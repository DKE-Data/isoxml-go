package isoxml

type Product struct {
	ProductId              string      `xml:"A,attr"`
	ProductIdDesignator    string      `xml:"B,attr"`
	ProductGroupIdRef      string      `xml:"C,attr,omitempty"`
	ValuePresentationIdRef string      `xml:"D,attr,omitempty"`
	QuantityDDI            string      `xml:"E,attr,omitempty"`
	ProductType            ProductType `xml:"F,attr,omitempty"`
	MixtureRecipeQuantity  string      `xml:"G,attr,omitempty"`
	DensityMassPerVolume   string      `xml:"H,attr,omitempty"`
	DensityMassPerCount    string      `xml:"I,attr,omitempty"`
	DensityVolumePerCount  string      `xml:"J,attr,omitempty"`
	// ProductRelation lists the ingredients when ProductType is Mixture or TemporaryMixture.
	ProductRelation []*ProductRelation `xml:"PRN,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// ProductType selects whether a Product is a single substance or a recipe.
// ISO 11783-10:2015 §D.42 (introduced in v4). When the attribute is absent,
// the Single semantics apply.
type ProductType string

const (
	ProductTypeSingle ProductType = "1" // default — a single product (no ProductRelation children)
	// reusable mixture recipe; ingredients listed via ProductRelation; selectable from FMIS/MICS product lists
	ProductTypeMixture          ProductType = "2"
	ProductTypeTemporaryMixture ProductType = "3" // ad-hoc field-mixed recipe; documented but not added to selectable product lists
)

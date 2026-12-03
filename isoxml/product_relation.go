package isoxml

// ProductRelation links one ingredient Product to the mixture Product that
// includes it. ISO 11783-10:2015 §D.45 (introduced in v4). A PRN appears only
// inside a Product whose ProductType is Mixture or TemporaryMixture; for a
// single Product it shall not be used.
//
// QuantityValue is the portion this ingredient contributes to the mixture,
// expressed in the unit of the referenced Product's QuantityDDI and relative
// to the parent's MixtureRecipeQuantity. The referenced Product shall itself
// carry QuantityDDI (and MixtureRecipeQuantity) so consumers can scale the
// recipe; it shall not be a mixture, and shall not reference the parent
// (no multi-level mixtures, no circular references).
type ProductRelation struct {
	ProductIdRef  string `xml:"A,attr"`
	QuantityValue int64  `xml:"B,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

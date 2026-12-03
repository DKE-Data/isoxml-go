package isoxml

// CropVariety describes a variety of a crop specified by CropType that can be
// cultivated on a partfield; each CropVariety belongs to a single CropType.
type CropVariety struct {
	CropVarietyId         string `xml:"A,attr"`
	CropVarietyDesignator string `xml:"B,attr"`
	// ProductIdRef references a Product (PDT) grouped within a ProductGroup of
	// type "CropType", cross-referencing a commodity with the CropVariety
	// attribute of a Partfield. Optional; introduced in ISO 11783-10 version 4.
	ProductIdRef string `xml:"C,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

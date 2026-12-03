package isoxml

// CropType describes a crop that can be cultivated on a partfield; it carries
// an id and a designator and may include a list of CropVariety entries.
type CropType struct {
	CropTypeId         string `xml:"A,attr"`
	CropTypeDesignator string `xml:"B,attr"`
	// ProductGroupIdRef references a ProductGroup of type "CropType" (PGP),
	// cross-referencing a commodity with the CropType attribute of a Partfield.
	// Optional; introduced in ISO 11783-10 version 4.
	ProductGroupIdRef string         `xml:"C,attr,omitempty"`
	CropVariety       []*CropVariety `xml:"CVT,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

package isoxml

type ProductGroup struct {
	ProductGroupId         string           `xml:"A,attr"`
	ProductGroupDesignator string           `xml:"B,attr"`
	ProductGroupType       ProductGroupType `xml:"C,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// ProductGroupType distinguishes a group of substance Products from a group
// of crop varieties (cross-referenced from CropType/CropVariety). ISO 11783-
// 10:2015 §D.44 (introduced in v4). When the attribute is absent, the
// ProductGroup semantics apply.
type ProductGroupType string

const (
	ProductGroupTypeProductGroup ProductGroupType = "1" // default — contains substance Products (e.g. "Herbicides")
	ProductGroupTypeCropType     ProductGroupType = "2" // contains crop varieties; cross-referenced by CropType.ProductGroupIdRef
)

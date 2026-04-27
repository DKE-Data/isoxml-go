package isoxml

type ProductGroup struct {
	ProductGroupId         string `xml:"A,attr"`
	ProductGroupDesignator string `xml:"B,attr"`
	ProductGroupType       string `xml:"C,attr"`
}

package isoxml

// GuidanceGroup (GGP) bundles GuidancePatterns intended to be used together
// on the same partfield (e.g. one mainfield pattern plus two headland
// patterns). ISO 11783-10:2015 §D.29. Added in version 4.
type GuidanceGroup struct {
	GuidanceGroupId         string             `xml:"A,attr"`
	GuidanceGroupDesignator string             `xml:"B,attr,omitempty"`
	GuidancePattern         []*GuidancePattern `xml:"GPN"`
	BoundaryPolygon         []*Polygon         `xml:"PLN,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

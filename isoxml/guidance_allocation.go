package isoxml

// GuidanceAllocation (GAN) records which GuidanceGroup a Task used, and from
// when, with the shifts the operator applied to its patterns.
// ISO 11783-10:2015 Annex D. Added in version 4.
type GuidanceAllocation struct {
	GuidanceGroupIdRef string           `xml:"A,attr"`
	AllocationStamp    *AllocationStamp `xml:"ASP"`
	GuidanceShift      []*GuidanceShift `xml:"GST,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// GuidanceShift (GST) is an offset the operator applied to a GuidancePattern
// while working. Shifts are in millimetres. ISO 11783-10:2015 Annex D. Added in
// version 4.
type GuidanceShift struct {
	GuidanceGroupIdRef   string           `xml:"A,attr"`
	GuidancePatternIdRef string           `xml:"B,attr"`
	GuidanceEastShift    int64            `xml:"C,attr,omitempty"`
	GuidanceNorthShift   int64            `xml:"D,attr,omitempty"`
	PropagationOffset    int64            `xml:"E,attr,omitempty"`
	AllocationStamp      *AllocationStamp `xml:"ASP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

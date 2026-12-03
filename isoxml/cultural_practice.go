package isoxml

// CulturalPractice describes one or a series of activities to realize an
// objective in crop production (e.g. "primary soil tillage", "seeding",
// "fertilization"); it carries an id and a designator and may reference a list
// of OperationTechniques that realize the practice.
type CulturalPractice struct {
	CulturalPracticeId          string                         `xml:"A,attr"`
	CulturalPracticeDesignator  string                         `xml:"B,attr"`
	OperationTechniqueReference []*OperationTechniqueReference `xml:"OTR,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

package isoxml

// OperationTechniqueReference contains a reference to a single
// OperationTechnique. It appears inside CulturalPractice to list the
// operation techniques that realize the practice.
type OperationTechniqueReference struct {
	OperationTechniqueIdRef string `xml:"A,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

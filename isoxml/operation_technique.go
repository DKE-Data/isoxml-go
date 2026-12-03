package isoxml

// OperationTechnique describes an operation technique such as "drilling",
// "spreading" or "gaseous"; it carries an id and a designator and is
// referenced from CulturalPractice via OperationTechniqueReference.
type OperationTechnique struct {
	OperationTechniqueId         string `xml:"A,attr"`
	OperationTechniqueDesignator string `xml:"B,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

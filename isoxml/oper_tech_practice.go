package isoxml

// OperTechPractice (OTP) provides a task-related assignment of the
// combination of a specific operation technique with a single cultural
// practice. It appears as a child of Task and references a
// CulturalPractice (required) and optionally an OperationTechnique.
type OperTechPractice struct {
	CulturalPracticeIdRef   string `xml:"A,attr"`
	OperationTechniqueIdRef string `xml:"B,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

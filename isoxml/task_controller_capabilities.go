package isoxml

// TaskControllerCapabilities (TCC) describes the task controller that wrote
// the transfer set. ISO 11783-10:2015 §D.47. Added in version 4.
type TaskControllerCapabilities struct {
	TaskControllerControlFunctionNAME string       `xml:"A,attr"`
	TaskControllerDesignator          string       `xml:"B,attr"`
	VersionNumber                     VersionMajor `xml:"C,attr"`
	// ProvidedCapabilities is the bit field of task controller
	// functionalities that the TC announces on the bus.
	ProvidedCapabilities           uint8 `xml:"D,attr"`
	NumberOfBoomsSectionControl    uint8 `xml:"E,attr"`
	NumberOfSectionsSectionControl uint8 `xml:"F,attr"`
	NumberOfControlChannels        uint8 `xml:"G,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// TaskControllerControlFunctionNAMEParsed decodes the task controller's
// ISO 11783-5 NAME.
func (t *TaskControllerCapabilities) TaskControllerControlFunctionNAMEParsed() (NAME, error) {
	return ParseNAME(t.TaskControllerControlFunctionNAME)
}

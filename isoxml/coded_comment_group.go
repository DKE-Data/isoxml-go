package isoxml

// CodedCommentGroup groups predefined CodedComments under a common label
// (for example "weeds") so mobile systems can navigate and select them more easily.
type CodedCommentGroup struct {
	CodedCommentGroupId         string `xml:"A,attr"`
	CodedCommentGroupDesignator string `xml:"B,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

package isoxml

// CodedCommentListValue provides a value to qualify a coded comment (e.g. "low",
// "medium", "high"); each one belongs to a single CodedComment and may be
// referenced from a CommentAllocation.
type CodedCommentListValue struct {
	CodedCommentListValueId         string `xml:"A,attr"`
	CodedCommentListValueDesignator string `xml:"B,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

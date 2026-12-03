package isoxml

// CommentAllocation allocates either a referenced CodedComment (optionally
// refined by a CodedCommentListValue) or a free-form operator comment to a
// task, pinned to a time and position by an embedded AllocationStamp.
type CommentAllocation struct {
	CodedCommentIdRef          string           `xml:"A,attr,omitempty"`
	CodedCommentListValueIdRef string           `xml:"B,attr,omitempty"`
	FreeCommentText            string           `xml:"C,attr,omitempty"`
	AllocationStamp            *AllocationStamp `xml:"ASP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

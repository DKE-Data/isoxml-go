package isoxml

// CodedComment is a predefined comment that can be attached to a task,
// optionally grouped via CodedCommentGroupIdRef and optionally refined by a
// list of CodedCommentListValue qualifiers (e.g. low, medium, high).
type CodedComment struct {
	CodedCommentId         string                   `xml:"A,attr"`
	CodedCommentDesignator string                   `xml:"B,attr"`
	CodedCommentScope      CodedCommentScope        `xml:"C,attr"`
	CodedCommentGroupIdRef string                   `xml:"D,attr,omitempty"`
	CodedCommentListValue  []*CodedCommentListValue `xml:"CCL,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// CodedCommentScope selects how a CodedComment applies. ISO 11783-10:2015 §D.5.
type CodedCommentScope string

const (
	CodedCommentScopePoint      CodedCommentScope = "1" // attached to a single position
	CodedCommentScopeGlobal     CodedCommentScope = "2" // applies to the whole task
	CodedCommentScopeContinuous CodedCommentScope = "3" // active over a time/position range; activating one forces 1 Hz time+position logging
)

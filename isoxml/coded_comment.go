package isoxml

// CodedComment is a predefined comment that can be attached to a task,
// optionally grouped via CodedCommentGroupIdRef and optionally refined by a
// list of CodedCommentListValue qualifiers (e.g. low, medium, high).
type CodedComment struct {
	CodedCommentId         string `xml:"A,attr"`
	CodedCommentDesignator string `xml:"B,attr"`
	CodedCommentScope      string `xml:"C,attr"`
	CodedCommentGroupIdRef string `xml:"D,attr,omitempty"`
	CodedCommentListValue  []*CodedCommentListValue `xml:"CCL,omitempty"`
}

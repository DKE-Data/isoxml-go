package isoxml

// ExternalFileReference refers to an XML file external to the main TASKDATA.XML.
// An external file can only include top-level XML elements (those that can
// appear under ISO11783_TaskData), and inside a single external file only one
// type of top-level element may be specified. Recursive use of XFR or XFC
// elements is not permitted.
type ExternalFileReference struct {
	Filename string           `xml:"A,attr"`
	Filetype ExternalFileType `xml:"B,attr"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// ExternalFileType selects the format of an externally referenced file.
// ISO 11783-10:2015 §D.55. Only one value is currently defined.
type ExternalFileType string

const (
	ExternalFileTypeXML ExternalFileType = "1"
)

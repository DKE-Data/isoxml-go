package isoxml

// AttachedFile (AFE) announces a file that travels with the transfer set but
// is not an ISO 11783-10 XML element file, such as the link list
// LINKLIST.XML. ISO 11783-10:2015 Annex D. Added in version 4.
type AttachedFile struct {
	FilenameWithExtension string               `xml:"A,attr"`
	Preserve              AttachedFilePreserve `xml:"B,attr"`
	ManufacturerGLN       string               `xml:"C,attr"`
	FileType              uint8                `xml:"D,attr"`
	FileVersion           string               `xml:"E,attr,omitempty"`
	FileLength            uint64               `xml:"F,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// AttachedFilePreserve tells a receiving system whether it must keep the
// attached file and send it back with the next transfer.
type AttachedFilePreserve string

const (
	AttachedFilePreserveNo  AttachedFilePreserve = "1" // the receiver may drop the file
	AttachedFilePreserveYes AttachedFilePreserve = "2" // the receiver keeps the file and returns it unchanged
)

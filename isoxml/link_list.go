package isoxml

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
)

// LinkListFilename is the fixed name of the link list file in a transfer set.
const LinkListFilename = "LINKLIST.XML"

// ISO11783LinkList is the root of LINKLIST.XML, which links the object IDs of
// a transfer set to stable identifiers such as UUIDs or URIs.
// ISO 11783-10:2015 Annex E. Added in version 4.
type ISO11783LinkList struct {
	XMLName                            xml.Name           `xml:"ISO11783LinkList"`
	VersionMajorAttr                   VersionMajor       `xml:"VersionMajor,attr"`
	VersionMinorAttr                   string             `xml:"VersionMinor,attr"`
	ManagementSoftwareManufacturerAttr string             `xml:"ManagementSoftwareManufacturer,attr"`
	ManagementSoftwareVersionAttr      string             `xml:"ManagementSoftwareVersion,attr"`
	TaskControllerManufacturerAttr     string             `xml:"TaskControllerManufacturer,attr,omitempty"`
	TaskControllerVersionAttr          string             `xml:"TaskControllerVersion,attr,omitempty"`
	FileVersionAttr                    string             `xml:"FileVersion,attr,omitempty"`
	DataTransferOriginAttr             DataTransferOrigin `xml:"DataTransferOrigin,attr"`
	LinkGroup                          []*LinkGroup       `xml:"LGP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// LinkGroup (LGP) groups links of one kind, for example all UUIDs, or all
// identifiers in one manufacturer's namespace.
type LinkGroup struct {
	LinkGroupId         string        `xml:"A,attr"`
	LinkGroupType       LinkGroupType `xml:"B,attr"`
	ManufacturerGLN     string        `xml:"C,attr,omitempty"`
	LinkGroupNamespace  string        `xml:"D,attr,omitempty"`
	LinkGroupDesignator string        `xml:"E,attr,omitempty"`
	Link                []*Link       `xml:"LNK,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// LinkGroupType says what the LinkValues of a LinkGroup are.
type LinkGroupType string

const (
	LinkGroupTypeUUID                    LinkGroupType = "1" // RFC 4122 UUIDs
	LinkGroupTypeManufacturerProprietary LinkGroupType = "2" // identifiers in the namespace of ManufacturerGLN
	LinkGroupTypeUniqueResolvableURI     LinkGroupType = "3" // URIs that identify the object
	LinkGroupTypeInformationalURI        LinkGroupType = "4" // URIs that point to information about the object
)

// Link (LNK) links one object ID of the transfer set, such as "PFD1", to a
// LinkValue.
type Link struct {
	ObjectIdRef    string `xml:"A,attr"`
	LinkValue      string `xml:"B,attr"`
	LinkDesignator string `xml:"C,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// LinksFor returns every link of the object with the given ID, in document
// order, together with the group each link belongs to.
func (l *ISO11783LinkList) LinksFor(objectID string) []LinkWithGroup {
	var links []LinkWithGroup
	for _, group := range l.LinkGroup {
		for _, link := range group.Link {
			if link.ObjectIdRef == objectID {
				links = append(links, LinkWithGroup{Group: group, Link: link})
			}
		}
	}
	return links
}

// LinkWithGroup is a Link with the LinkGroup it belongs to.
type LinkWithGroup struct {
	Group *LinkGroup
	Link  *Link
}

// UnmarshalLinkList unmarshals LINKLIST.XML bytes in any encoding that
// NewXMLDecoder accepts.
func UnmarshalLinkList(data []byte) (*ISO11783LinkList, error) {
	return ReadLinkList(bytes.NewReader(data))
}

// ReadLinkList unmarshals LINKLIST.XML from an io.Reader in any encoding that
// NewXMLDecoder accepts.
func ReadLinkList(r io.Reader) (*ISO11783LinkList, error) {
	var linkList ISO11783LinkList
	if err := NewXMLDecoder(r).Decode(&linkList); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrParsingXML, err)
	}
	return &linkList, nil
}

// MarshalLinkList produces the XML encoding of an ISO11783LinkList, including
// the XML declaration header.
func MarshalLinkList(linkList *ISO11783LinkList) ([]byte, error) {
	body, err := xml.MarshalIndent(linkList, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}

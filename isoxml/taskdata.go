package isoxml

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
)

type ISO11783TaskData struct {
	XMLName                            xml.Name           `xml:"ISO11783_TaskData"`
	VersionMajorAttr                   VersionMajor       `xml:"VersionMajor,attr"`
	VersionMinorAttr                   string             `xml:"VersionMinor,attr"`
	ManagementSoftwareManufacturerAttr string             `xml:"ManagementSoftwareManufacturer,attr"`
	ManagementSoftwareVersionAttr      string             `xml:"ManagementSoftwareVersion,attr"`
	TaskControllerManufacturerAttr     string             `xml:"TaskControllerManufacturer,attr,omitempty"`
	TaskControllerVersionAttr          string             `xml:"TaskControllerVersion,attr,omitempty"`
	DataTransferOriginAttr             DataTransferOrigin `xml:"DataTransferOrigin,attr"`
	// LangAttr is the language of the transfer set as an ISO 639-1 language
	// code, optionally with an ISO 3166-1 country code ("en", "de-DE").
	LangAttr                   string                        `xml:"lang,attr,omitempty"`
	AttachedFile               []*AttachedFile               `xml:"AFE,omitempty"`
	BaseStation                []*BaseStation                `xml:"BSN,omitempty"`
	CodedComment               []*CodedComment               `xml:"CCT,omitempty"`
	CodedCommentGroup          []*CodedCommentGroup          `xml:"CCG,omitempty"`
	ColourLegend               []*ColourLegend               `xml:"CLD,omitempty"`
	CropType                   []*CropType                   `xml:"CTP,omitempty"`
	CulturalPractice           []*CulturalPractice           `xml:"CPC,omitempty"`
	Customer                   []*Customer                   `xml:"CTR,omitempty"`
	Farm                       []*Farm                       `xml:"FRM,omitempty"`
	Device                     []*Device                     `xml:"DVC,omitempty"`
	OperationTechnique         []*OperationTechnique         `xml:"OTQ,omitempty"`
	Partfield                  []*Partfield                  `xml:"PFD,omitempty"`
	Product                    []*Product                    `xml:"PDT,omitempty"`
	ProductGroup               []*ProductGroup               `xml:"PGP,omitempty"`
	TaskControllerCapabilities []*TaskControllerCapabilities `xml:"TCC,omitempty"`
	Task                       []*Task                       `xml:"TSK,omitempty"`
	ValuePresentation          []*ValuePresentation          `xml:"VPN,omitempty"`
	Worker                     []*Worker                     `xml:"WKR,omitempty"`
	ExternalFileReference      []*ExternalFileReference      `xml:"XFR,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// DataTransferOrigin identifies which system most recently generated this
// data transfer file set. ISO 11783-10:2015 §D.32.
type DataTransferOrigin string

const (
	DataTransferOriginFMIS DataTransferOrigin = "1" // Farm Management Information System (the office-side software)
	DataTransferOriginMICS DataTransferOrigin = "2" // Mobile Implement Control System (the in-cab task controller)
)

// VersionMajor is the major release number of ISO 11783-10 that the file
// claims to meet. ISO 11783-10:2015 §D.32. The same set of tokens is reused
// by TaskControllerCapabilities.VersionNumber (§D.47) and the LinkList root
// (§E.2 — LinkList currently allows only "4"). Tokens label stages of the
// standard's publication lifecycle, not feature levels.
type VersionMajor string

const (
	VersionMajorDIS    VersionMajor = "0" // DIS — Draft International Standard
	VersionMajorFDIS1  VersionMajor = "1" // FDIS.1 — Final Draft International Standard, first edition
	VersionMajorFDIS2  VersionMajor = "2" // FDIS.2 — first edition published as an International Standard
	VersionMajorE2DIS  VersionMajor = "3" // E2.DIS — second edition Draft International Standard
	VersionMajorE2FDIS VersionMajor = "4" // E2.FDIS — second edition Final Draft International Standard (the version most modern files use)
)

var (
	ErrFilePathEmpty = errors.New("file path cannot be empty")
	ErrReadingFile   = errors.New("failed to read file")
	ErrParsingXML    = errors.New("failed to parse XML")
)

// ParseTaskData reads and unmarshals a TASKDATA.XML file from disk.
func ParseTaskData(filePath string) (*ISO11783TaskData, error) {
	if filePath == "" {
		return nil, ErrFilePathEmpty
	}

	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrReadingFile, err)
	}
	return UnmarshalTaskData(fileContent)
}

// UnmarshalTaskData unmarshals TASKDATA.XML bytes into an ISO11783TaskData.
// The bytes may use any encoding that NewXMLDecoder accepts.
func UnmarshalTaskData(data []byte) (*ISO11783TaskData, error) {
	var taskdata ISO11783TaskData
	if err := NewXMLDecoder(bytes.NewReader(data)).Decode(&taskdata); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrParsingXML, err)
	}
	return &taskdata, nil
}

// ReadTaskData unmarshals TASKDATA.XML from an io.Reader. The content may use
// any encoding that NewXMLDecoder accepts.
func ReadTaskData(r io.Reader) (*ISO11783TaskData, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrReadingFile, err)
	}
	return UnmarshalTaskData(data)
}

// MarshalTaskData produces the XML encoding of an ISO11783TaskData, including
// the XML declaration header.
func MarshalTaskData(taskdata *ISO11783TaskData) ([]byte, error) {
	body, err := xml.MarshalIndent(taskdata, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), body...), nil
}

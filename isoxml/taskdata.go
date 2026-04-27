package isoxml

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
)

type ISO11783TaskData struct {
	XMLName                            xml.Name             `xml:"ISO11783_TaskData"`
	VersionMajorAttr                   string               `xml:"VersionMajor,attr"`
	VersionMinorAttr                   string               `xml:"VersionMinor,attr"`
	ManagementSoftwareManufacturerAttr string               `xml:"ManagementSoftwareManufacturer,attr"`
	ManagementSoftwareVersionAttr      string               `xml:"ManagementSoftwareVersion,attr"`
	TaskControllerManufacturerAttr     string               `xml:"TaskControllerManufacturer,attr,omitempty"`
	TaskControllerVersionAttr          string               `xml:"TaskControllerVersion,attr,omitempty"`
	DataTransferOriginAttr             string               `xml:"DataTransferOrigin,attr"`
	CCT                                []*CodedComment      `xml:"CCT,omitempty"`
	CCG                                []*CodedCommentGroup `xml:"CCG,omitempty"`
	CLD                                []*ColourLegend      `xml:"CLD,omitempty"`
	CTP                                []*CropType          `xml:"CTP,omitempty"`
	CPC                                []*CulturalPractice  `xml:"CPC,omitempty"`
	Customer                           []*Customer          `xml:"CTR,omitempty"`
	Farm                               []*Farm              `xml:"FRM,omitempty"`
	DVC                                []*Device            `xml:"DVC,omitempty"`
	OTQ                                []*OperationTechnique `xml:"OTQ,omitempty"`
	Partfield                          []*Partfield         `xml:"PFD,omitempty"`
	Product                            []*Product           `xml:"PDT,omitempty"`
	ProductGroup                       []*ProductGroup      `xml:"PGP,omitempty"`
	Task                               []*Task              `xml:"TSK,omitempty"`
	ValuePresentation                  []*ValuePresentation `xml:"VPN,omitempty"`
	WKR                                []*Worker            `xml:"WKR,omitempty"`
	XFR                                []*ExternalFileReference `xml:"XFR,omitempty"`
}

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
func UnmarshalTaskData(data []byte) (*ISO11783TaskData, error) {
	var taskdata ISO11783TaskData
	if err := xml.Unmarshal(data, &taskdata); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrParsingXML, err)
	}
	return &taskdata, nil
}

// ReadTaskData unmarshals TASKDATA.XML from an io.Reader.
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

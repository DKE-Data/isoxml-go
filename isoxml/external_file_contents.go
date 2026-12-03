package isoxml

import "encoding/xml"

// ExternalFileContents (XFC) is the root of an external XML file that an
// ExternalFileReference points to. It holds top-level elements that would
// otherwise sit directly under ISO11783_TaskData. ISO 11783-10 allows one
// element type per file; the model accepts any mix, and never XFR.
type ExternalFileContents struct {
	XMLName                    xml.Name                      `xml:"XFC"`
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

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// mergeInto appends every element of c to the matching list of td, after
// the elements td already holds.
func (c *ExternalFileContents) mergeInto(td *ISO11783TaskData) {
	td.AttachedFile = append(td.AttachedFile, c.AttachedFile...)
	td.BaseStation = append(td.BaseStation, c.BaseStation...)
	td.CodedComment = append(td.CodedComment, c.CodedComment...)
	td.CodedCommentGroup = append(td.CodedCommentGroup, c.CodedCommentGroup...)
	td.ColourLegend = append(td.ColourLegend, c.ColourLegend...)
	td.CropType = append(td.CropType, c.CropType...)
	td.CulturalPractice = append(td.CulturalPractice, c.CulturalPractice...)
	td.Customer = append(td.Customer, c.Customer...)
	td.Farm = append(td.Farm, c.Farm...)
	td.Device = append(td.Device, c.Device...)
	td.OperationTechnique = append(td.OperationTechnique, c.OperationTechnique...)
	td.Partfield = append(td.Partfield, c.Partfield...)
	td.Product = append(td.Product, c.Product...)
	td.ProductGroup = append(td.ProductGroup, c.ProductGroup...)
	td.TaskControllerCapabilities = append(td.TaskControllerCapabilities, c.TaskControllerCapabilities...)
	td.Task = append(td.Task, c.Task...)
	td.ValuePresentation = append(td.ValuePresentation, c.ValuePresentation...)
	td.Worker = append(td.Worker, c.Worker...)
}

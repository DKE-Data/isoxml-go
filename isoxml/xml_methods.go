// UnmarshalXML and MarshalXML of every element type of the model. TestModel_ElementTypesKeepTheirXML checks that none is missing.

package isoxml

import "encoding/xml"

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *AllocationStamp) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *AllocationStamp) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *AttachedFile) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *AttachedFile) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *BaseStation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *BaseStation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *CodedComment) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *CodedComment) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *CodedCommentGroup) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *CodedCommentGroup) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *CodedCommentListValue) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *CodedCommentListValue) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ColourLegend) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ColourLegend) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ColourRange) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ColourRange) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *CommentAllocation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *CommentAllocation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Connection) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Connection) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ControlAssignment) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ControlAssignment) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *CropType) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *CropType) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *CropVariety) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *CropVariety) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *CulturalPractice) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *CulturalPractice) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Customer) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Customer) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *DataLogTrigger) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *DataLogTrigger) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *DataLogValue) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *DataLogValue) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Device) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Device) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *DeviceAllocation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *DeviceAllocation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *DeviceElement) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *DeviceElement) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *DeviceObjectReference) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *DeviceObjectReference) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *DeviceProcessData) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *DeviceProcessData) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *DeviceProperty) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *DeviceProperty) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *DeviceValuePresentation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *DeviceValuePresentation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ExternalFileContents) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ExternalFileContents) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ExternalFileReference) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ExternalFileReference) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Farm) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Farm) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Grid) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Grid) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *GuidanceAllocation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *GuidanceAllocation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *GuidanceGroup) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *GuidanceGroup) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *GuidancePattern) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *GuidancePattern) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *GuidanceShift) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *GuidanceShift) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ISO11783LinkList) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ISO11783LinkList) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ISO11783TaskData) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ISO11783TaskData) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *LineString) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *LineString) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Link) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Link) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *LinkGroup) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *LinkGroup) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *OperTechPractice) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *OperTechPractice) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *OperationTechnique) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *OperationTechnique) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *OperationTechniqueReference) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *OperationTechniqueReference) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Partfield) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Partfield) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Polygon) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Polygon) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Position) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Position) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ProcessDataVariable) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ProcessDataVariable) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Product) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Product) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ProductAllocation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ProductAllocation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ProductGroup) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ProductGroup) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ProductRelation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ProductRelation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Task) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Task) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *TaskControllerCapabilities) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *TaskControllerCapabilities) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Time) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Time) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *TimeLog) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *TimeLog) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *TreatmentZone) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *TreatmentZone) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *ValuePresentation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *ValuePresentation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *Worker) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *Worker) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

// UnmarshalXML decodes the element and keeps unknown attributes and
// elements, and which attributes were present, for writing it back.
func (x *WorkerAllocation) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	return decodeElement(d, &start, x, &x.node)
}

// MarshalXML encodes the element as it was read, or by its struct tags.
func (x *WorkerAllocation) MarshalXML(e *xml.Encoder, start xml.StartElement) error {
	return marshalNode(e, start, x, &x.node)
}

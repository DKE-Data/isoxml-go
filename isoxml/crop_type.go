package isoxml

// CropType describes a crop that can be cultivated on a partfield; it carries
// an id and a designator and may include a list of CropVariety entries.
type CropType struct {
	CropTypeId         string `xml:"A,attr"`
	CropTypeDesignator string `xml:"B,attr"`
	CropVariety        []*CropVariety `xml:"CVT,omitempty"`
}

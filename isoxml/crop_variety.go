package isoxml

// CropVariety describes a variety of a crop specified by CropType that can be
// cultivated on a partfield; each CropVariety belongs to a single CropType.
type CropVariety struct {
	CropVarietyId         string `xml:"A,attr"`
	CropVarietyDesignator string `xml:"B,attr"`
}

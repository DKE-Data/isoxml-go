package isoxml

type TreatmentZone struct {
	TreatmentZoneCode       uint8                  `xml:"A,attr"`
	TreatmentZoneDesignator string                 `xml:"B,attr,omitempty"`
	TreatmentZoneColour     uint8                  `xml:"C,attr,omitempty"`
	Polygon                 []*Polygon             `xml:"PLN,omitempty"`
	ProcessDataVariable     []*ProcessDataVariable `xml:"PDV,omitempty"`
}

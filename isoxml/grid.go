package isoxml

type Grid struct {
	GridMinimumNorthPosition float64 `xml:"A,attr"`
	GridMinimumEastPosition  float64 `xml:"B,attr"`
	GridCellNorthSize        float64 `xml:"C,attr"`
	GridCellEastSize         float64 `xml:"D,attr"`
	GridMaximumColumn        uint64  `xml:"E,attr"`
	GridMaximumRow           uint64  `xml:"F,attr"`
	Filename                 string  `xml:"G,attr"`
	Filelength               uint64  `xml:"H,attr,omitempty"`
	GridType                 string  `xml:"I,attr"`
	TreatmentZoneCode        uint8   `xml:"J,attr,omitempty"`
}

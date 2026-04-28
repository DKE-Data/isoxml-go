package isoxml

type Grid struct {
	GridMinimumNorthPosition float64  `xml:"A,attr"`
	GridMinimumEastPosition  float64  `xml:"B,attr"`
	GridCellNorthSize        float64  `xml:"C,attr"`
	GridCellEastSize         float64  `xml:"D,attr"`
	GridMaximumColumn        uint64   `xml:"E,attr"`
	GridMaximumRow           uint64   `xml:"F,attr"`
	Filename                 string   `xml:"G,attr"`
	Filelength               uint64   `xml:"H,attr,omitempty"`
	GridType                 GridType `xml:"I,attr"`
	TreatmentZoneCode        uint8    `xml:"J,attr,omitempty"`
}

// GridType selects the binary encoding of the gridcell file backing a
// site-specific (prescription) Task. ISO 11783-10:2015 §D.27 (file format
// detail in §8.6.2).
type GridType string

const (
	GridTypeType1 GridType = "1" // each cell carries a TreatmentZoneCode (1 byte) referencing a TZN inside the Task
	GridTypeType2 GridType = "2" // each cell carries the raw process-data values directly, sharing one TZN template (Grid.TreatmentZoneCode)
)

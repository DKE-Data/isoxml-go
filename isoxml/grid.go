package isoxml

type Grid struct {
	GridMinimumNorthPosition Decimal9 `xml:"A,attr"`
	GridMinimumEastPosition  Decimal9 `xml:"B,attr"`
	// Cell sizes are xs:double, which unlike xs:decimal permits exponent notation
	// (§8.6.2's own example writes C="1.5E-3").
	GridCellNorthSize float64  `xml:"C,attr"`
	GridCellEastSize  float64  `xml:"D,attr"`
	GridMaximumColumn uint64   `xml:"E,attr"`
	GridMaximumRow    uint64   `xml:"F,attr"`
	Filename          string   `xml:"G,attr"`
	Filelength        uint64   `xml:"H,attr,omitempty"`
	GridType          GridType `xml:"I,attr"`
	TreatmentZoneCode uint8    `xml:"J,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// GridType selects the binary encoding of the gridcell file backing a
// site-specific (prescription) Task. ISO 11783-10:2015 §D.27 (file format
// detail in §8.6.2).
type GridType string

const (
	GridTypeType1 GridType = "1" // each cell carries a TreatmentZoneCode (1 byte) referencing a TZN inside the Task
	GridTypeType2 GridType = "2" // each cell carries the raw process-data values directly, sharing one TZN template (Grid.TreatmentZoneCode)
)

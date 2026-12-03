package isoxml

type Point struct {
	PointType       PointType `xml:"A,attr"`
	PointDesignator string    `xml:"B,attr,omitempty"`
	PointNorth      Decimal9  `xml:"C,attr"`
	PointEast       Decimal9  `xml:"D,attr"`
	PointUp         int64     `xml:"E,attr,omitempty"`
	PointColour     uint8     `xml:"F,attr,omitempty"`
	PointId         string    `xml:"G,attr,omitempty"`
	// PointHorizontalAccuracy and PointVerticalAccuracy are the GNSS
	// accuracy in metres (0 to 65).
	PointHorizontalAccuracy Decimal `xml:"H,attr,omitempty"`
	PointVerticalAccuracy   Decimal `xml:"I,attr,omitempty"`
	// Filename and Filelength name a binary file of points
	// (PNT[0-9]{5}.BIN) that replaces the attributes of this element.
	Filename   string `xml:"J,attr,omitempty"`
	Filelength uint64 `xml:"K,attr,omitempty"`
	// BinaryFields lists, for a binary point, the attributes whose values
	// the file holds. ISO 11783-10 marks them with an empty value in the
	// XML; unmarshalling records them here and marshalling writes them
	// empty again. The struct fields of these attributes are zero.
	BinaryFields PointFields `xml:"-"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// PointType classifies the meaning of a Point. ISO 11783-10:2015 §D.38.
type PointType string

const (
	PointTypeFlag                    PointType = "1"  // operator-visible annotation; PointDesignator surfaces as a message
	PointTypeOther                   PointType = "2"  // unclassified
	PointTypeFieldAccess             PointType = "3"  // v4+ — gate / entry where machinery enters the field
	PointTypeStorage                 PointType = "4"  // v4+ — on-field stockpile (e.g. seed pallet, fuel)
	PointTypeObstacle                PointType = "5"  // v4+ — point obstacle to warn against (pole, rock, …)
	PointTypeGuidanceReferenceA      PointType = "6"  // v4+ — A point of an A-B guidance line
	PointTypeGuidanceReferenceB      PointType = "7"  // v4+ — B point of an A-B guidance line
	PointTypeGuidanceReferenceCenter PointType = "8"  // v4+ — centre of a pivot guidance pattern
	PointTypeGuidancePoint           PointType = "9"  // v4+ — intermediate guidance point (Curve/Spiral); not A, B, or Center
	PointTypePartfieldReferencePoint PointType = "10" // v4+ — administrative reference location for the field (e.g. centroid)
	PointTypeHomebase                PointType = "11" // v4+ — farm yard / depot
)

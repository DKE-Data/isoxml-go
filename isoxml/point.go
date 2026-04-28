package isoxml

type Point struct {
	PointType       PointType `xml:"A,attr"`
	PointDesignator string    `xml:"B,attr,omitempty"`
	PointNorth      float64   `xml:"C,attr"`
	PointEast       float64   `xml:"D,attr"`
	PointUp         int64     `xml:"E,attr,omitempty"`
	PointColour     uint8     `xml:"F,attr,omitempty"`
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

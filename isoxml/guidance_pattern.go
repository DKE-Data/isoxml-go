package isoxml

// GuidancePattern (GPN) describes a guidance line geometry plus the metadata
// needed to propagate it across the field. ISO 11783-10:2015 §D.30.
// Added in version 4.
type GuidancePattern struct {
	GuidancePatternId                   string                              `xml:"A,attr"`
	GuidancePatternDesignator           string                              `xml:"B,attr,omitempty"`
	GuidancePatternType                 GuidancePatternType                 `xml:"C,attr"`
	GuidancePatternOptions              GuidancePatternOptions              `xml:"D,attr,omitempty"`
	GuidancePatternPropagationDirection GuidancePatternPropagationDirection `xml:"E,attr,omitempty"`
	GuidancePatternExtension            GuidancePatternExtension            `xml:"F,attr,omitempty"`
	GuidancePatternHeading              Decimal                             `xml:"G,attr,omitempty"`
	GuidancePatternRadius               uint64                              `xml:"H,attr,omitempty"`
	GuidancePatternGNSSMethod           GuidancePatternGNSSMethod           `xml:"I,attr,omitempty"`
	GuidancePatternHorizontalAccuracy   Decimal                             `xml:"J,attr,omitempty"`
	GuidancePatternVerticalAccuracy     Decimal                             `xml:"K,attr,omitempty"`
	BaseStationIdRef                    string                              `xml:"L,attr,omitempty"`
	OriginalSRID                        string                              `xml:"M,attr,omitempty"`
	NumberOfSwathsLeft                  uint64                              `xml:"N,attr,omitempty"`
	NumberOfSwathsRight                 uint64                              `xml:"O,attr,omitempty"`
	LineString                          *LineString                         `xml:"LSG"`
	BoundaryPolygon                     []*Polygon                          `xml:"PLN,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// GuidancePatternType selects the geometric class of a GuidancePattern.
// ISO 11783-10:2015 §D.30 (attribute C). The LineString point classification
// (PointType A / B / Center / Point) follows from this choice.
type GuidancePatternType string

const (
	GuidancePatternTypeAB     GuidancePatternType = "1" // A-B line — two points (PointType 6 and 7)
	GuidancePatternTypeAPlus  GuidancePatternType = "2" // A+ heading — one point (PointType 6) + GuidancePatternHeading
	GuidancePatternTypeCurve  GuidancePatternType = "3" // adaptive curve — A, intermediate Guidance Points, B
	GuidancePatternTypePivot  GuidancePatternType = "4" // pivot — Center point (PointType 8), optionally A and B for partial circle
	GuidancePatternTypeSpiral GuidancePatternType = "5" // spiral — A, intermediate Guidance Points, B
)

// GuidancePatternOptions is reserved for pivot patterns (§D.30 attribute D).
type GuidancePatternOptions string

const (
	GuidancePatternOptionClockwise        GuidancePatternOptions = "1"
	GuidancePatternOptionCounterClockwise GuidancePatternOptions = "2"
	GuidancePatternOptionFullCircle       GuidancePatternOptions = "3"
)

// GuidancePatternPropagationDirection indicates how parallel offset lines
// grow from the original. Direction is taken while standing on point A and
// looking toward the next point. §D.30 attribute E.
type GuidancePatternPropagationDirection string

const (
	GuidancePropagateBoth      GuidancePatternPropagationDirection = "1"
	GuidancePropagateLeftOnly  GuidancePatternPropagationDirection = "2"
	GuidancePropagateRightOnly GuidancePatternPropagationDirection = "3"
	GuidancePropagateNone      GuidancePatternPropagationDirection = "4"
)

// GuidancePatternExtension controls whether guidance continues past A or B.
// §D.30 attribute F.
type GuidancePatternExtension string

const (
	GuidanceExtensionBoth      GuidancePatternExtension = "1"
	GuidanceExtensionFirstOnly GuidancePatternExtension = "2" // from A only
	GuidanceExtensionLastOnly  GuidancePatternExtension = "3" // from B only
	GuidanceExtensionNone      GuidancePatternExtension = "4"
)

// GuidancePatternGNSSMethod mirrors the NMEA 2000 GNSS Method parameter
// (values 1–8) plus two non-NMEA tokens for desktop/other origins.
// §D.30 attribute I. Note value 0 ("no GPS fix") is allowed by the V4 XSD
// but not listed in the 2015 standard's table.
type GuidancePatternGNSSMethod string

const (
	GuidanceGNSSNoFix     GuidancePatternGNSSMethod = "0"
	GuidanceGNSSFix       GuidancePatternGNSSMethod = "1"
	GuidanceGNSSDGNSS     GuidancePatternGNSSMethod = "2"
	GuidanceGNSSPrecise   GuidancePatternGNSSMethod = "3"
	GuidanceGNSSRTKFixed  GuidancePatternGNSSMethod = "4"
	GuidanceGNSSRTKFloat  GuidancePatternGNSSMethod = "5"
	GuidanceGNSSEstimated GuidancePatternGNSSMethod = "6"
	GuidanceGNSSManual    GuidancePatternGNSSMethod = "7"
	GuidanceGNSSSimulated GuidancePatternGNSSMethod = "8"
	GuidanceGNSSDesktop   GuidancePatternGNSSMethod = "16"
	GuidanceGNSSOther     GuidancePatternGNSSMethod = "17"
)

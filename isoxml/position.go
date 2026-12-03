package isoxml

// Position describes a measured GPS position. It is included by AllocationStamp
// and by Time — in the latter case it logs the position at which DataLogValues
// were recorded. PositionNorth/PositionEast are WGS84 decimal degrees,
// PositionUp is altitude in millimetres, PositionStatus is the NMEA 2000
// MethodGNSS code (see PositionStatus), PDOP/HDOP are quality metrics,
// NumberOfSatellites is the used-satellite count, and GpsUtcTime / GpsUtcDate
// together locate the fix in UTC (milliseconds since midnight / days since
// 1980-01-01).
type Position struct {
	PositionNorth      Decimal9       `xml:"A,attr"`
	PositionEast       Decimal9       `xml:"B,attr"`
	PositionUp         int64          `xml:"C,attr,omitempty"`
	PositionStatus     PositionStatus `xml:"D,attr"`
	PDOP               Decimal        `xml:"E,attr,omitempty"`
	HDOP               Decimal        `xml:"F,attr,omitempty"`
	NumberOfSatellites uint8          `xml:"G,attr,omitempty"`
	GpsUtcTime         uint64         `xml:"H,attr,omitempty"`
	GpsUtcDate         uint16         `xml:"I,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// PositionStatus is the NMEA 2000 MethodGNSS code (0–15) reported with a
// fix. ISO 11783-10:2015 §D.40. Values 9–13 are reserved by NMEA 2000 and
// have no constants here.
type PositionStatus string

const (
	PositionStatusNoGPSFix     PositionStatus = "0"  // no fix
	PositionStatusGNSSFix      PositionStatus = "1"  // standard GNSS (single-frequency, no corrections)
	PositionStatusDGNSSFix     PositionStatus = "2"  // Differential GNSS (e.g. SBAS / WAAS / EGNOS corrections)
	PositionStatusPreciseGNSS  PositionStatus = "3"  // precise GNSS — no SA, P-code, dual-frequency atmospheric correction
	PositionStatusRTKFixedInt  PositionStatus = "4"  // Real-Time Kinematic with fixed-integer ambiguity — centimetre-level
	PositionStatusRTKFloat     PositionStatus = "5"  // Real-Time Kinematic float (integer ambiguity not resolved) — decimetre-level
	PositionStatusEstimatedDR  PositionStatus = "6"  // dead-reckoning estimate (no live fix)
	PositionStatusManualInput  PositionStatus = "7"  // operator-entered position
	PositionStatusSimulateMode PositionStatus = "8"  // simulator output, not a real fix
	PositionStatusError        PositionStatus = "14" // GNSS receiver reports an error
	PositionStatusNotAvailable PositionStatus = "15" // status is unknown / not reported
)

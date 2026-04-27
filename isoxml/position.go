package isoxml

// Position describes a measured GPS position. It is included by AllocationStamp
// and by Time — in the latter case it logs the position at which DataLogValues
// were recorded. PositionNorth/PositionEast are WGS84 decimal degrees,
// PositionUp is altitude in millimetres, PositionStatus is the NMEA 2000
// MethodGNSS code (0–15), PDOP/HDOP are quality metrics, NumberOfSatellites
// is the used-satellite count, and GpsUtcTime / GpsUtcDate together locate
// the fix in UTC (milliseconds since midnight / days since 1980-01-01).
type Position struct {
	PositionNorth      float64 `xml:"A,attr"`
	PositionEast       float64 `xml:"B,attr"`
	PositionUp         int64   `xml:"C,attr,omitempty"`
	PositionStatus     string  `xml:"D,attr"`
	PDOP               float64 `xml:"E,attr,omitempty"`
	HDOP               float64 `xml:"F,attr,omitempty"`
	NumberOfSatellites uint8   `xml:"G,attr,omitempty"`
	GpsUtcTime         uint64  `xml:"H,attr,omitempty"`
	GpsUtcDate         uint16  `xml:"I,attr,omitempty"`
}

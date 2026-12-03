package isoxml

// BaseStation (BSN) is a fixed GNSS correction base station with its WGS84
// position. ISO 11783-10:2015 Annex D. Added in version 4.
type BaseStation struct {
	BaseStationId         string   `xml:"A,attr"`
	BaseStationDesignator string   `xml:"B,attr"`
	BaseStationNorth      Decimal9 `xml:"C,attr"`
	BaseStationEast       Decimal9 `xml:"D,attr"`
	BaseStationUp         int64    `xml:"E,attr"` // millimetres above the WGS84 ellipsoid

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

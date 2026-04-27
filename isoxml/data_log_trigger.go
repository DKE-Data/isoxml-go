package isoxml

// DataLogTrigger specifies which ProcessDataVariable (identified by DDI) shall
// be logged as DataLogValues during task processing, together with the
// bit-flagged log method (time/distance interval, threshold limits, on change,
// total), optional interval and threshold parameters, an optional
// DeviceElement/ValuePresentation reference, and optional PGN bit-range
// selection for logging values from a parameter group.
type DataLogTrigger struct {
	DataLogDDI              string `xml:"A,attr"`
	DataLogMethod           uint8  `xml:"B,attr"`
	DataLogDistanceInterval int64  `xml:"C,attr,omitempty"`
	DataLogTimeInterval     int64  `xml:"D,attr,omitempty"`
	DataLogThresholdMinimum int64  `xml:"E,attr,omitempty"`
	DataLogThresholdMaximum int64  `xml:"F,attr,omitempty"`
	DataLogThresholdChange  int64  `xml:"G,attr,omitempty"`
	DeviceElementIdRef      string `xml:"H,attr,omitempty"`
	ValuePresentationIdRef  string `xml:"I,attr,omitempty"`
	DataLogPGN              uint64 `xml:"J,attr,omitempty"`
	DataLogPGNStartBit      uint8  `xml:"K,attr,omitempty"`
	DataLogPGNStopBit       uint8  `xml:"L,attr,omitempty"`
}

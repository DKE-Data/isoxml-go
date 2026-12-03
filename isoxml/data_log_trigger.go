package isoxml

// DataLogTrigger specifies which ProcessDataVariable (identified by DDI) shall
// be logged as DataLogValues during task processing, together with the
// bit-flagged log method (time/distance interval, threshold limits, on change,
// total), optional interval and threshold parameters, an optional
// DeviceElement/ValuePresentation reference, and optional PGN bit-range
// selection for logging values from a parameter group.
type DataLogTrigger struct {
	DataLogDDI              string        `xml:"A,attr"`
	DataLogMethod           DataLogMethod `xml:"B,attr"`
	DataLogDistanceInterval int64         `xml:"C,attr,omitempty"`
	DataLogTimeInterval     int64         `xml:"D,attr,omitempty"`
	DataLogThresholdMinimum int64         `xml:"E,attr,omitempty"`
	DataLogThresholdMaximum int64         `xml:"F,attr,omitempty"`
	DataLogThresholdChange  int64         `xml:"G,attr,omitempty"`
	DeviceElementIdRef      string        `xml:"H,attr,omitempty"`
	ValuePresentationIdRef  string        `xml:"I,attr,omitempty"`
	DataLogPGN              uint64        `xml:"J,attr,omitempty"`
	DataLogPGNStartBit      uint8         `xml:"K,attr,omitempty"`
	DataLogPGNStopBit       uint8         `xml:"L,attr,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// DataLogMethod is a bit-flag (1–31) selecting how the TC should sample the
// requested DDI. ISO 11783-10:2015 §D.17. Time/distance/on-change methods
// combine freely; the threshold-limits bit gates them. The "total" bit is
// independent. The same five bit values are surfaced by
// DeviceProcessData.DeviceProcessDataTriggerMethods (§D.23) — a method
// chosen here must be in the device's supported set.
type DataLogMethod uint8

const (
	DataLogMethodTimeInterval     DataLogMethod = 1  // sample every N milliseconds (DataLogTimeInterval)
	DataLogMethodDistanceInterval DataLogMethod = 2  // sample every N millimetres travelled (DataLogDistanceInterval)
	DataLogMethodThresholdLimits  DataLogMethod = 4  // sample only while value is within DataLogThresholdMinimum..Maximum
	DataLogMethodOnChange         DataLogMethod = 8  // sample when value changes by ≥ DataLogThresholdChange
	DataLogMethodTotal            DataLogMethod = 16 // running total — emitted once per Time element, independent of the other bits
)

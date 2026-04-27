package isoxml

import "time"

// Time records a time event on a Task or inside a TimeLog template: a Start
// (xs:dateTime), an optional Stop or Duration (seconds) making the interval
// finite, a Type code (1=Planned, 2=Preliminary, 4=Effective, 5=Ineffective,
// 6=Repair, 7=Clearing, 8=Powered Down; 3 deprecated), up to two Positions
// marking start/stop locations, and a list of DataLogValue samples.
type Time struct {
	Start        string           `xml:"A,attr"`
	Stop         string           `xml:"B,attr,omitempty"`
	Duration     uint64           `xml:"C,attr,omitempty"`
	Type         string           `xml:"D,attr"`
	Position     []*Position      `xml:"PTN,omitempty"`
	DataLogValue []*DataLogValue  `xml:"DLV,omitempty"`
}

// StartTime parses the Start xs:dateTime attribute into a time.Time.
//
// If the raw string carries a timezone (Z or explicit offset), loc is ignored.
// If the raw string has no timezone, the value is resolved in loc; passing
// loc == nil in that case returns ErrNoTimezone so the ambiguity is surfaced
// to the caller rather than silently defaulted to UTC.
//
// An empty Start is treated as an error; check the field before calling.
func (t *Time) StartTime(loc *time.Location) (time.Time, error) {
	return parseISOXMLDateTime(t.Start, loc)
}

// StopTime parses the Stop xs:dateTime attribute. Same Location rules as StartTime.
func (t *Time) StopTime(loc *time.Location) (time.Time, error) {
	return parseISOXMLDateTime(t.Stop, loc)
}

// Elapsed converts the raw Duration (seconds) into a time.Duration.
// Returns zero when Duration is zero.
func (t *Time) Elapsed() time.Duration {
	return time.Duration(t.Duration) * time.Second
}

// IsFinite reports whether this Time entry defines a bounded interval.
// Per ISO 11783-10 §D.48, an entry with only Start set is open-ended;
// setting either Stop or a non-zero Duration closes the interval.
func (t *Time) IsFinite() bool {
	return t.Stop != "" || t.Duration > 0
}

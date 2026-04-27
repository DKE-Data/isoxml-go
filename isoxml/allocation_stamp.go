package isoxml

import "time"

// AllocationStamp records an allocation event with a start time, an optional
// stop or duration, an allocation type (planned or effective), and optionally
// up to two Position elements marking the start and stop.
type AllocationStamp struct {
	Start    string    `xml:"A,attr"`
	Stop     string    `xml:"B,attr,omitempty"`
	Duration uint64    `xml:"C,attr,omitempty"`
	Type     string    `xml:"D,attr"`
	Position *Position `xml:"PTN,omitempty"`
}

// StartTime parses the Start xs:dateTime attribute into a time.Time.
//
// If the raw string carries a timezone (Z or explicit offset), loc is ignored.
// If the raw string has no timezone, the value is resolved in loc; passing
// loc == nil in that case returns ErrNoTimezone so the ambiguity is surfaced
// to the caller rather than silently defaulted to UTC.
//
// An empty Start is treated as an error; check the field before calling.
func (s *AllocationStamp) StartTime(loc *time.Location) (time.Time, error) {
	return parseISOXMLDateTime(s.Start, loc)
}

// StopTime parses the Stop xs:dateTime attribute. Same Location rules as StartTime.
func (s *AllocationStamp) StopTime(loc *time.Location) (time.Time, error) {
	return parseISOXMLDateTime(s.Stop, loc)
}

// Elapsed converts the raw Duration (seconds) into a time.Duration.
// Returns zero when Duration is zero.
func (s *AllocationStamp) Elapsed() time.Duration {
	return time.Duration(s.Duration) * time.Second
}

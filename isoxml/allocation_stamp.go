package isoxml

import "time"

// AllocationStamp records an allocation event with a start time, an optional
// stop or duration, an allocation type (planned or effective), and optionally
// up to two Position elements marking the start and stop.
type AllocationStamp struct {
	Start    string              `xml:"A,attr"`
	Stop     string              `xml:"B,attr,omitempty"`
	Duration uint64              `xml:"C,attr,omitempty"`
	Type     AllocationStampType `xml:"D,attr"`
	Position *Position           `xml:"PTN,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// AllocationStampType classifies an AllocationStamp. ISO 11783-10:2015 §D.2.
// Note the spec defines only values 1 and 4 — there is no value 2 or 3 here.
type AllocationStampType string

const (
	AllocationStampTypePlanned   AllocationStampType = "1" // supplied by FMIS (office-side scheduling)
	AllocationStampTypeEffective AllocationStampType = "4" // recorded by MICS (the actual allocation that happened in the field)
)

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
	//nolint:gosec // G115: assumes spec-valid input (ISO 11783-10 caps Duration at 4294967294 s); larger values overflow.
	return time.Duration(s.Duration) * time.Second
}

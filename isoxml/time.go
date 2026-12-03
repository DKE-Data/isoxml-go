package isoxml

import "time"

// Time records a time event on a Task or inside a TimeLog template: a Start
// (xs:dateTime), an optional Stop or Duration (seconds) making the interval
// finite, a Type (see TimeType), up to two Positions marking start/stop
// locations, and a list of DataLogValue samples.
type Time struct {
	Start        string          `xml:"A,attr"`
	Stop         string          `xml:"B,attr,omitempty"`
	Duration     uint64          `xml:"C,attr,omitempty"`
	Type         TimeType        `xml:"D,attr"`
	Position     []*Position     `xml:"PTN,omitempty"`
	DataLogValue []*DataLogValue `xml:"DLV,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// TimeType classifies a Time entry. ISO 11783-10:2015 §D.48.
type TimeType string

const (
	TimeTypePlanned     TimeType = "1" // FMIS-supplied schedule (planned start/stop or duration); max one per Task
	TimeTypePreliminary TimeType = "2" // recorded preliminary work time (e.g. setup, manoeuvring) — see Annex G
	// v4 deprecates this value: it adds no detail beyond Preliminary, but older producers still emit it, so it is kept for round-trip parsing
	TimeTypePreparation TimeType = "3"
	TimeTypeEffective   TimeType = "4" // recorded productive task time; the catch-all when the MICS does not break time down further
	TimeTypeIneffective TimeType = "5" // recorded non-productive time within the task (e.g. waiting)
	TimeTypeRepair      TimeType = "6" // recorded repair / maintenance time
	TimeTypeClearing    TimeType = "7" // recorded clearing time (e.g. unblocking, cleaning)
	TimeTypePoweredDown TimeType = "8" // v4+ — machine of which the TC is a part was powered down
)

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
	//nolint:gosec // G115: assumes spec-valid input (ISO 11783-10 caps Duration at 4294967294 s); larger values overflow.
	return time.Duration(t.Duration) * time.Second
}

// IsFinite reports whether this Time entry defines a bounded interval.
// Per ISO 11783-10 §D.48, an entry with only Start set is open-ended;
// setting either Stop or a non-zero Duration closes the interval.
func (t *Time) IsFinite() bool {
	return t.Stop != "" || t.Duration > 0
}

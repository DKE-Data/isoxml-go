package efdi

import (
	"errors"
	"fmt"
	"strings"
)

// DefaultMaxWarnings is the number of warnings a Warnings keeps when its
// Max is zero.
const DefaultMaxWarnings = 100

// ErrNoReadableTimeLog means that a relaxed conversion skipped every time
// log of an input that has time logs, or every record of those that have
// records. The error is a *WarningsError that lists the warnings.
var ErrNoReadableTimeLog = errors.New("efdi: no readable time log")

// WarningKind tells what a relaxed conversion skipped.
type WarningKind string

// The kinds of Warning.
const (
	// WarningSkippedTimeLog: a time log was left out, because its files are
	// missing or unreadable or because an earlier time log has its name.
	WarningSkippedTimeLog WarningKind = "skipped time log"
	// WarningSkippedEntry: a zip entry that is not a valid protobuf message
	// was left out.
	WarningSkippedEntry WarningKind = "skipped entry"
	// WarningSkippedRecord: a record was left out.
	WarningSkippedRecord WarningKind = "skipped record"
	// WarningSkippedValue: a value, or a whole value column (a DLV), was
	// left out.
	WarningSkippedValue WarningKind = "skipped value"
	// WarningSkippedReference: a reference to an object that is missing, or
	// of the wrong kind, was left out.
	WarningSkippedReference WarningKind = "skipped reference"
	// WarningSkippedElement: an element of the device description was left
	// out.
	WarningSkippedElement WarningKind = "skipped element"
	// WarningDroppedAttribute: an attribute was written or read as unset.
	WarningDroppedAttribute WarningKind = "dropped attribute"
)

// Warning is a part of the input that a relaxed conversion skipped instead
// of failing. The location fields that do not apply are empty or zero.
type Warning struct {
	Kind WarningKind
	// File is the file or zip entry the problem is in, such as
	// "TLG00001.bin", "TLG00001.BIN", "TASKDATA.XML" or
	// "DeviceDescription.bin".
	File string
	// TimeLog is the name of the time log, such as "TLG00001".
	TimeLog string
	// Record is the number of the record in its time log, counting from 1
	// and including the records skipped before it.
	Record int
	// Element names the element: an ISOXML ID or DLV, or an EFDI device
	// object, such as "DLV 2", "DET9", "device 1 object 12".
	Element string
	// Err is the error the strict conversion fails with.
	Err error
}

// String describes the warning with its location.
func (w Warning) String() string {
	var b strings.Builder
	b.WriteString(string(w.Kind))
	for _, part := range []struct{ label, value string }{
		{"", w.File}, {"time log ", w.TimeLog}, {"record ", recordNumber(w.Record)}, {"", w.Element},
	} {
		if part.value != "" {
			b.WriteString(", ")
			b.WriteString(part.label)
			b.WriteString(part.value)
		}
	}
	if w.Err != nil {
		b.WriteString(": ")
		b.WriteString(w.Err.Error())
	}
	return b.String()
}

func recordNumber(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprint(n)
}

// Warnings collects the warnings of a relaxed conversion. It keeps the
// first Max warnings and counts the rest, so that its memory stays bounded
// however broken the input is. Its zero value is ready to use. It is not
// safe for concurrent use.
type Warnings struct {
	// Max is the number of warnings kept; zero means DefaultMaxWarnings.
	Max int

	list    []Warning
	dropped int
}

func (w *Warnings) add(x *Warning) {
	if w == nil {
		return
	}
	limit := w.Max
	if limit <= 0 {
		limit = DefaultMaxWarnings
	}
	if len(w.list) >= limit {
		w.dropped++
		return
	}
	w.list = append(w.list, *x)
}

// List returns the warnings kept, in the order they occurred.
func (w *Warnings) List() []Warning {
	if w == nil {
		return nil
	}
	return w.list
}

// Dropped returns the number of warnings beyond Max, which were counted but
// not kept.
func (w *Warnings) Dropped() int {
	if w == nil {
		return 0
	}
	return w.dropped
}

// Len returns the number of warnings, kept or not.
func (w *Warnings) Len() int {
	return len(w.List()) + w.Dropped()
}

// String lists the warnings kept, one per line, and the number of the
// others.
func (w *Warnings) String() string {
	var b strings.Builder
	for i := range w.List() {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(w.list[i].String())
	}
	if n := w.Dropped(); n > 0 {
		fmt.Fprintf(&b, "\nand %d more", n)
	}
	return b.String()
}

// WarningsError is the error of a relaxed conversion that found nothing to
// convert: it wraps Err, ErrNoReadableTimeLog, and lists the warnings that
// explain why.
type WarningsError struct {
	Err      error
	Warnings []Warning
	// Dropped is the number of further warnings that were not kept.
	Dropped int
}

func (e *WarningsError) Error() string {
	w := Warnings{list: e.Warnings, dropped: e.Dropped}
	return fmt.Sprintf("%v; %d warnings:\n%s", e.Err, w.Len(), w.String())
}

func (e *WarningsError) Unwrap() error {
	return e.Err
}

// Relaxed makes a conversion convert what it can read of partially broken
// input and skip the rest, instead of failing; each skip adds a Warning to
// w. The functions that take a ReadOption
// accept it: StreamTaskDataSet, FromTaskDataSet, StreamTimeLogSetZip,
// ReadTimeLogSetZip and TimeLogSet.Stream. A TimeLogStream made with it
// also relaxes ExportZip, WriteISOXML and WriteISOXMLZip; TimeLogStream.
// SetOptions relaxes a stream made otherwise. w may be nil to keep no
// warnings but those of a WarningsError.
//
// What a relaxed conversion skips, where the strict one fails:
//   - reading ISOXML: a time log whose header or binary file is missing or
//     whose header does not parse; a record cut short by the end of the
//     file or with a value index the header lacks; a DLV that refers to a
//     missing device element, or a parameter group DLV (DFFE) without its
//     PGN, start bit or stop bit, which leaves out its values; a TLG C that
//     is not a number (the time log has type C_NOTSET); the second and
//     later time logs with the same name (the first is kept);
//   - device description attributes of ISOXML that do not parse or lie out
//     of range: a DPD, DPT or DVP is left out, an attribute of the root, a
//     DVC or a DET is converted as unset;
//   - reading an EFDI zip: an entry that is not a valid protobuf message;
//   - writing ISOXML: a device description element out of range, or with
//     an object ID taken, is left out, and a reference to a missing object
//     or one of the wrong kind; a client NAME or label of the wrong length
//     is written empty; a record without a valid start, with a time before
//     1980 or beyond the time log's 65535 days, with an altitude or a
//     position status beyond its field, or with a coordinate out of range
//     or not a number; a value beyond 32 bits, a value of a device element
//     the description lacks, of a DDI above FFFF or of a column beyond the
//     255th;
//   - exporting: a record without a start, or whose moved start is out of
//     range, is left out when ReplaceTime moves the records; of two time
//     logs with the same name, the second is left out.
//
// An input that has time logs, none of which is readable, still fails,
// with a *WarningsError wrapping ErrNoReadableTimeLog: every time log was
// skipped, or every record of the time logs that have records; empty time
// logs do not count as readable then. Other
// errors fail as in strict mode: a size limit, a cancelled context, a zip
// that cannot be opened, a missing device description where one is
// needed, and invalid options.
func Relaxed(w *Warnings) ReadOption {
	return func(c *readConfig) {
		kept := w
		if kept == nil {
			kept = &Warnings{}
		}
		c.relax = &relaxer{warnings: kept}
	}
}

// relaxer turns errors into warnings in a relaxed conversion. A nil
// relaxer is strict.
type relaxer struct {
	warnings *Warnings
}

// skip returns err in strict mode. In relaxed mode it adds a warning with
// err and returns nil.
func (r *relaxer) skip(err error, w Warning) error { //nolint:gocritic // hugeParam: a literal at each call site.
	if r == nil {
		return err
	}
	w.Err = err
	r.warnings.add(&w)
	return nil
}

// relaxed reports whether r relaxes.
func (r *relaxer) relaxed() bool {
	return r != nil
}

// fail returns the error of a relaxed conversion that found nothing to
// convert.
func (r *relaxer) fail() error {
	return &WarningsError{Err: ErrNoReadableTimeLog, Warnings: r.warnings.List(), Dropped: r.warnings.Dropped()}
}

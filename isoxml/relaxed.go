package isoxml

import (
	"encoding/xml"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
)

// DefaultMaxWarnings is the number of warnings a Warnings keeps when its
// Max is zero.
const DefaultMaxWarnings = 100

// WarningKind tells what a relaxed read skipped.
type WarningKind string

const (
	// WarningDroppedAttribute means that an attribute value did not parse
	// and was dropped: the field keeps its zero value and is written as if
	// the attribute were absent.
	WarningDroppedAttribute WarningKind = "dropped attribute"
	// WarningSkippedRecord means that a time log record could not be read
	// whole and was skipped (see TimeLogRecordError).
	WarningSkippedRecord WarningKind = "skipped record"
)

// Warning is a problem that a relaxed read skipped instead of failing.
type Warning struct {
	Kind WarningKind
	// File is the path of the XML file in the transfer set, or of the
	// binary file for a skipped record. It is empty for a record of a
	// decoder made with NewTimeLogDecoder.
	File string
	// Record is the number of a skipped record, counting from 1 and
	// including the broken records.
	Record int
	// Line and Column locate the end of the element's start tag in File,
	// for a dropped attribute.
	Line, Column int
	// Element is the element name, such as "DPD".
	Element string
	// Attribute is the attribute name, such as "D", and Value its value as
	// read.
	Attribute, Value string
	// Err is the error the strict read fails with.
	Err error
}

// String describes the warning with its location.
func (w Warning) String() string {
	if w.Kind == WarningSkippedRecord {
		if w.File == "" {
			return fmt.Sprintf("%s: %v", w.Kind, w.Err)
		}
		return fmt.Sprintf("%s: %s: %v", w.File, w.Kind, w.Err)
	}
	return fmt.Sprintf("%s:%d:%d: %s: %s %s=%q: %v", w.File, w.Line, w.Column, w.Kind, w.Element, w.Attribute, w.Value, w.Err)
}

// Warnings collects the warnings of a relaxed read. It keeps the first Max
// warnings and counts the rest, so that its memory stays bounded however
// broken the input is. Its zero value is ready to use. It is not safe for
// concurrent use.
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
	for i, x := range w.List() {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(x.String())
	}
	if n := w.Dropped(); n > 0 {
		fmt.Fprintf(&b, "\nand %d more", n)
	}
	return b.String()
}

// Relaxed makes ReadTaskDataSet read a set whose XML files have attribute
// values that do not parse, such as xs:decimal "abc" or a byte of 300:
// such a value is dropped, the field keeps its zero value and is written as
// if the attribute were absent, and a warning naming the file, the line,
// the element and the attribute is added to w. XML that is not well-formed,
// a missing file and a set above WithMaxXMLBytes still fail. Time log
// headers, which OpenTimeLog reads, are read strictly: an attribute of a
// header that does not parse fails OpenTimeLog with
// ErrInvalidTimeLogHeader, so that opening a time log again warns of
// nothing and changes no shared state. w may be nil to drop the warnings.
// Without Relaxed, an attribute that does not parse fails the read with
// ErrParsingXML.
//
// Passed to OpenTimeLog or NewTimeLogDecoder, Relaxed makes the decoder
// skip a record that cannot be read whole and add a WarningSkippedRecord
// to w, instead of returning a *TimeLogRecordError. A relaxed set does not
// relax its time logs: OpenTimeLog takes the option itself, so that
// decoders running at the same time can each have their own Warnings.
func Relaxed(w *Warnings) ReadOption {
	return func(o *readOptions) {
		o.relaxed = true
		o.warnings = w
	}
}

// relaxedSink is where the decoder of a relaxed read reports a dropped
// attribute.
type relaxedSink struct {
	warnings *Warnings
	file     string
}

// relaxedDecoders maps the decoder of each relaxed read in progress to its
// sink: the UnmarshalXML methods get only the decoder.
var (
	relaxedDecoders sync.Map // *xml.Decoder → *relaxedSink
	relaxedReads    atomic.Int64
)

// relax registers d as the decoder of a relaxed read of file until the
// returned function is called.
func relax(d *xml.Decoder, w *Warnings, file string) (done func()) {
	relaxedReads.Add(1)
	relaxedDecoders.Store(d, &relaxedSink{warnings: w, file: file})
	return func() {
		relaxedDecoders.Delete(d)
		relaxedReads.Add(-1)
	}
}

// sinkOf returns the sink of d, or nil when d decodes strictly.
func sinkOf(d *xml.Decoder) *relaxedSink {
	if relaxedReads.Load() == 0 {
		return nil
	}
	v, ok := relaxedDecoders.Load(d)
	if !ok {
		return nil
	}
	return v.(*relaxedSink)
}

// drop reports an attribute that did not parse.
func (s *relaxedSink) drop(d *xml.Decoder, element string, a xml.Attr, err error) {
	line, column := d.InputPos()
	s.warnings.add(&Warning{
		Kind:      WarningDroppedAttribute,
		File:      s.file,
		Line:      line,
		Column:    column,
		Element:   element,
		Attribute: a.Name.Local,
		Value:     a.Value,
		Err:       err,
	})
}

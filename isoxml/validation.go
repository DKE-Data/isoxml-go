package isoxml

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// Severity says how serious a Finding is.
type Severity int

const (
	// SeverityWarning marks data that breaks a rule but can still be used.
	SeverityWarning Severity = iota + 1
	// SeverityError marks data that is wrong.
	SeverityError
	// SeverityFatal marks a file that could not be read at all.
	SeverityFatal
)

// String returns "warning", "error" or "fatal".
func (s Severity) String() string {
	switch s {
	case SeverityWarning:
		return "warning"
	case SeverityError:
		return "error"
	case SeverityFatal:
		return "fatal"
	}
	return fmt.Sprintf("Severity(%d)", int(s))
}

// MarshalText encodes the severity as its String form.
func (s Severity) MarshalText() ([]byte, error) {
	return []byte(s.String()), nil
}

// Rule identifies the check behind a Finding. The identifiers are stable.
type Rule string

// The rules a validation applies. Severities follow IO-Tool's Java validator:
// a value that cannot be parsed is an error, a value outside its limits a
// warning, except where noted.
const (
	// RuleElementUnknown: the element has no rule in the rule set (warning).
	RuleElementUnknown Rule = "element.unknown"
	// RuleAttributeMissing: a required attribute is absent (error).
	RuleAttributeMissing Rule = "attribute.missing"
	// RuleAttributeInvalid: the value cannot be parsed as the attribute's
	// type (error).
	RuleAttributeInvalid Rule = "attribute.invalid"
	// RuleAttributeRange: a number is outside its limits (warning; an error
	// for a DDI above FFFE and a negative enumeration value).
	RuleAttributeRange Rule = "attribute.range"
	// RuleAttributeTooLong: a string has more characters than maxlength, or
	// a hex value more bytes than maxbytes (warning).
	RuleAttributeTooLong Rule = "attribute.too-long"
	// RuleAttributeLength: a string does not have exactly length characters
	// (warning).
	RuleAttributeLength Rule = "attribute.length"
	// RuleAttributeFormat: an ID does not look like "ABC123" or "ABC-123"
	// (warning).
	RuleAttributeFormat Rule = "attribute.format"
	// RuleAttributeEnum: an enumeration value has no entry in the rule's
	// value table (error).
	RuleAttributeEnum Rule = "attribute.enum"
	// RuleAttributeUnknown: the attribute has no rule in the rule set
	// (warning).
	RuleAttributeUnknown Rule = "attribute.unknown"
	// RuleReferenceUnresolved: no element has the referenced ID, or no
	// enclosing element has a child with the referenced object ID (error).
	RuleReferenceUnresolved Rule = "reference.unresolved"
	// RuleReferenceTarget: the referenced element is not of a kind the rule
	// allows (error). Not applied with WithIOToolScope.
	RuleReferenceTarget Rule = "reference.target"
	// RuleContentMin: the element has fewer children of a kind than required
	// (warning).
	RuleContentMin Rule = "content.min"
	// RuleContentMax: the element has more children of a kind than allowed
	// (warning).
	RuleContentMax Rule = "content.max"
	// RuleContentUnexpected: the element has a child of a kind it may not
	// contain (warning).
	RuleContentUnexpected Rule = "content.unexpected"
	// RuleFileMissing: a file the set refers to is missing (fatal for
	// TASKDATA.XML and external files, an error for TLG headers and
	// LINKLIST.XML).
	RuleFileMissing Rule = "file.missing"
	// RuleXMLMalformed: a file is not well-formed XML or uses an unsupported
	// encoding (fatal for TASKDATA.XML and external files, an error for TLG
	// headers and LINKLIST.XML).
	RuleXMLMalformed Rule = "xml.malformed"
)

// Finding is one rule violation.
type Finding struct {
	Rule     Rule
	Severity Severity
	Location Location
	// Value is the offending attribute value, the tag of the child element
	// for content rules, or the missing file name for RuleFileMissing.
	Value string
	// Message describes the violation in English. Its wording follows
	// IO-Tool's Java validator.
	Message string
}

// String formats the finding as IO-Tool's Java validator did, without the
// severity: the location and the message, separated by ": ".
func (f Finding) String() string {
	loc := f.Location.String()
	if loc == "" {
		return f.Message
	}
	return loc + ": " + f.Message
}

// Location says where in a transfer set a Finding is.
type Location struct {
	// File is the path of the XML file in the set.
	File string
	// Line is the line of the end of the element's start tag, or 0 when the
	// finding is about the whole file.
	Line int
	// Elements lead from the root element of File to the element.
	Elements []LocationElement
	// Attribute is the XML name of the attribute, such as "A", or empty when
	// the finding is about the element.
	Attribute string
	// AttributeName is the attribute's name in the rule set, such as
	// "partfieldDesignator", or Attribute for an unknown attribute.
	AttributeName string
	// AttributeType is the attribute's type in the rule set, such as
	// "string", or "unknown".
	AttributeType string
}

// LocationElement is one step of a Location's element path.
type LocationElement struct {
	Tag string
	// Label names the element: its ID, else its object ID, else the value of
	// its first designator, label or name attribute, else the element's name
	// in the rule set. It is empty for an element without a rule.
	Label string
}

// Path writes the element path as IO-Tool's Java validator did: each
// element as TAG(label), separated by dots, with "null" for an empty label.
// It is the file name when the location has no elements.
func (l Location) Path() string { //nolint:gocritic // a value receiver keeps values usable as fmt.Stringer
	if len(l.Elements) == 0 {
		return l.File
	}
	var b strings.Builder
	for i, e := range l.Elements {
		if i > 0 {
			b.WriteByte('.')
		}
		label := e.Label
		if label == "" {
			label = "null"
		}
		b.WriteString(e.Tag + "(" + label + ")")
	}
	return b.String()
}

// String is Path, followed for an attribute by ".name(type)".
func (l Location) String() string {
	if l.Attribute == "" || len(l.Elements) == 0 {
		return l.Path()
	}
	return l.Path() + "." + l.AttributeName + "(" + l.AttributeType + ")"
}

// ValidateOption configures a validation.
type ValidateOption func(*validateOptions)

type validateOptions struct {
	ioToolScope bool
	maxXMLBytes int64
}

// WithIOToolScope reports what IO-Tool's Java validator reported, so that
// results stay comparable with it. It checks only the root element of
// TASKDATA.XML and its direct children (the elements of external files
// count as children of the root, XFR elements do not), and it skips TLG
// headers, LINKLIST.XML and RuleReferenceTarget. Without it, every element
// of every XML file in the set is checked.
func WithIOToolScope() ValidateOption {
	return func(o *validateOptions) { o.ioToolScope = true }
}

// WithValidationMaxXMLBytes limits the bytes of all XML files read together,
// after decompression, as WithMaxXMLBytes does for reading a set. A larger
// set fails with ErrSetTooLarge.
func WithValidationMaxXMLBytes(n int64) ValidateOption {
	return func(o *validateOptions) { o.maxXMLBytes = n }
}

// ValidateTaskDataSet checks the transfer set in fsys against the rule set.
// It finds TASKDATA.XML and its companion files as ReadTaskDataSet does, but
// it reads the XML itself, so it also checks files that ReadTaskDataSet
// rejects.
//
// Problems with the data are returned as findings, including a missing or
// unreadable TASKDATA.XML (a fatal finding, and then the only one). A file
// counts as not well-formed when its elements nest deeper than 64 levels.
// The error is non-nil only when fsys cannot be listed or opened, or the
// size limit is exceeded.
//
// Findings come in a stable order: file by file (TASKDATA.XML, the external
// files in the order of their XFR elements, LINKLIST.XML, the TLG headers in
// document order), and within a file element by element in document order.
// For one element: an unknown element first, then its attributes in the
// order of their XML names followed by unknown attributes in document
// order, each with its value finding before its reference finding, then
// its content findings.
func (rs *RuleSet) ValidateTaskDataSet(fsys fs.FS, opts ...ValidateOption) ([]Finding, error) {
	o := validateOptions{}
	for _, opt := range opts {
		opt(&o)
	}
	v := newSetValidator(rs, fsys, o)
	return v.run()
}

// ValidateTaskDataSetDir validates the transfer set in the directory dir.
func (rs *RuleSet) ValidateTaskDataSetDir(dir string, opts ...ValidateOption) ([]Finding, error) {
	if dir == "" {
		return nil, ErrFilePathEmpty
	}
	return rs.ValidateTaskDataSet(os.DirFS(dir), opts...)
}

// ValidateTaskDataSetZip validates the transfer set in a zip archive. Data
// that is not a zip archive yields a fatal RuleFileMissing finding for
// TASKDATA.XML, as IO-Tool's Java validator reports it.
func (rs *RuleSet) ValidateTaskDataSetZip(r io.ReaderAt, size int64, opts ...ValidateOption) ([]Finding, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		f := fileMissing(TaskDataFilename, SeverityFatal)
		f.Message += ": " + err.Error()
		return []Finding{f}, nil
	}
	return rs.ValidateTaskDataSet(zr, opts...)
}

// ValidateXML checks one XML file against a section of the rule set, at
// every depth. References are resolved within the file. name is used as
// Location.File. A file that cannot be read to its end, or is not
// well-formed, yields a fatal RuleXMLMalformed finding. The error is non-nil
// only when section is not in the rule set.
func (rs *RuleSet) ValidateXML(section RuleSection, name string, r io.Reader) ([]Finding, error) {
	if _, ok := rs.sections[section]; !ok {
		return nil, fmt.Errorf("%w: unknown section %q", ErrInvalidRuleSet, section)
	}
	doc, finding, err := parseValidationDoc(rs, section, name, r)
	if err != nil {
		return nil, err
	}
	if doc == nil {
		finding.Severity = SeverityFatal
		return []Finding{finding}, nil
	}
	c := newChecker(rs, false)
	c.register(doc)
	return c.check(doc, scopeAll), nil
}

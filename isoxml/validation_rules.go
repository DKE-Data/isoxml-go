package isoxml

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// RuleSection names a section of a rule file. Each section describes the
// elements of one kind of XML file.
type RuleSection string

const (
	// RuleSectionTaskData describes TASKDATA.XML and the external files that
	// XFR elements refer to.
	RuleSectionTaskData RuleSection = "taskdata"
	// RuleSectionLogData describes the XML headers of TLG timelogs.
	RuleSectionLogData RuleSection = "logdata"
	// RuleSectionLinkList describes LINKLIST.XML.
	RuleSectionLinkList RuleSection = "linklist"
)

// Attribute types a rule file may use.
const (
	attrTypeString   = "string"
	attrTypeID       = "id"
	attrTypeIDRef    = "idref"
	attrTypeOID      = "oid"
	attrTypeOIDRef   = "oidref"
	attrTypeHex      = "hex"
	attrTypeDDI      = "ddi"
	attrTypeLong     = "long"
	attrTypeULong    = "ulong"
	attrTypeUShort   = "ushort"
	attrTypeByte     = "byte"
	attrTypeDouble   = "double"
	attrTypeDecimal  = "decimal"
	attrTypeDateTime = "datetime"
	attrTypeEnum     = "enum"
	attrTypeUnknown  = "unknown"
)

var (
	// ErrInvalidRuleSet is returned by LoadRuleSet for a rule file that is
	// not valid JSON or uses a rule this package does not know.
	ErrInvalidRuleSet = errors.New("invalid validation rule set")

	//go:embed rules/isoxml.json
	defaultRules []byte

	defaultRuleSet = sync.OnceValue(func() *RuleSet {
		rs, err := LoadRuleSet(bytes.NewReader(defaultRules))
		if err != nil {
			panic(err) // the embedded file is covered by tests
		}
		return rs
	})
)

// numericBounds are the value limits of a numeric attribute type when an
// attribute rule does not set its own, and a rule file's typeFormats does not
// either. For the integer types they are the limits IO-Tool's Java validator
// applies. Unlike Java, which ignores typeFormats, this package applies its
// min and max; and a double or decimal without limits is unbounded, where
// Java would warn about zero and negative values. Neither difference shows
// with IO-Tool's rule file, which sets the same integer limits in
// typeFormats and gives every double and decimal attribute its own.
var numericBounds = map[string][2]float64{
	attrTypeOID:     {1, 65534},
	attrTypeOIDRef:  {1, 65534},
	attrTypeLong:    {math.MinInt32, math.MaxInt32},
	attrTypeULong:   {0, 4294967294},
	attrTypeUShort:  {0, 65535},
	attrTypeByte:    {0, 254},
	attrTypeDouble:  {math.Inf(-1), math.Inf(1)},
	attrTypeDecimal: {math.Inf(-1), math.Inf(1)},
}

// RuleSet is a parsed rule file in the format of IO-Tool's isoxml.json: for
// each element of a section, its attributes with their types and limits, and
// the child elements it may contain. A RuleSet is safe for concurrent use.
type RuleSet struct {
	sections map[RuleSection]map[string]*elementRule
}

type elementRule struct {
	tag   string
	name  string
	attrs []*attributeRule // ordered by key
	byKey map[string]*attributeRule
	// content is nil when the rule file gives no content rules, and then the
	// element's children are not checked.
	content     map[string]contentRule
	contentTags []string // sorted
}

type attributeRule struct {
	key       string
	name      string
	typ       string
	required  bool
	min, max  float64
	length    int // -1 when unset
	maxLength int // -1 when unset
	maxBytes  int // -1 when unset
	values    []*string
	refs      []string
}

type contentRule struct {
	min int
	max int // -1 when unbounded
}

// DefaultRuleSet returns the rule set this package ships, which is IO-Tool's
// isoxml.json; see rules/README.md for its source and licence.
func DefaultRuleSet() *RuleSet {
	return defaultRuleSet()
}

// LoadRuleSet reads a rule file in the format of IO-Tool's isoxml.json.
//
// Every rule in the file must be one this package applies. The regex of a
// typeFormats entry is the only exception: it is accepted and ignored,
// because values are checked by parsing them, as IO-Tool's Java validator
// does. Unknown sections, attribute types and rule properties fail with
// ErrInvalidRuleSet, so that a rule is never dropped silently.
func LoadRuleSet(r io.Reader) (*RuleSet, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var file rawRuleFile
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidRuleSet, err)
	}
	bounds, err := file.typeBounds()
	if err != nil {
		return nil, err
	}
	rs := &RuleSet{sections: map[RuleSection]map[string]*elementRule{}}
	for section, elements := range map[RuleSection]map[string]*rawElement{
		RuleSectionTaskData: file.TaskData,
		RuleSectionLogData:  file.LogData,
		RuleSectionLinkList: file.LinkList,
	} {
		rs.sections[section] = map[string]*elementRule{}
		for tag, raw := range elements {
			if raw == nil {
				return nil, fmt.Errorf("%w: %s %s: %w", ErrInvalidRuleSet, section, tag, errMissingRuleProp)
			}
			el, err := raw.build(tag, bounds)
			if err != nil {
				return nil, fmt.Errorf("%w: %s %s: %w", ErrInvalidRuleSet, section, tag, err)
			}
			rs.sections[section][tag] = el
		}
	}
	return rs, nil
}

func (rs *RuleSet) element(section RuleSection, tag string) *elementRule {
	return rs.sections[section][tag]
}

type rawRuleFile struct {
	TypeFormats map[string]rawTypeFormat `json:"typeFormats"`
	TaskData    map[string]*rawElement   `json:"taskdata"`
	LogData     map[string]*rawElement   `json:"logdata"`
	LinkList    map[string]*rawElement   `json:"linklist"`
}

type rawTypeFormat struct {
	Regex string      `json:"regex"`
	Min   *flexNumber `json:"min"`
	Max   *flexNumber `json:"max"`
}

type rawElement struct {
	Name    string                    `json:"name"`
	Attrib  map[string]*rawAttribute  `json:"attrib"`
	Content map[string]rawContentRule `json:"content"`
}

type rawAttribute struct {
	Name      string      `json:"name"`
	Type      string      `json:"type"`
	Required  *bool       `json:"required"`
	Min       *flexNumber `json:"min"`
	Max       *flexNumber `json:"max"`
	Length    *flexNumber `json:"length"`
	MaxLength *flexNumber `json:"maxlength"`
	MaxBytes  *flexNumber `json:"maxbytes"`
	Values    []*string   `json:"values"`
	Ref       []string    `json:"ref"`
}

type rawContentRule struct {
	Min *flexNumber `json:"min"`
	Max *flexNumber `json:"max"`
}

// flexNumber is a JSON number, or a string holding one, as org.json's optInt
// and optDouble accept both.
type flexNumber float64

func (n *flexNumber) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		s = string(b)
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("%w: %s", errNotANumber, b)
	}
	*n = flexNumber(f)
	return nil
}

func (n *flexNumber) intOr(def int) int {
	if n == nil {
		return def
	}
	return int(*n)
}

func (f rawRuleFile) typeBounds() (map[string][2]float64, error) {
	bounds := make(map[string][2]float64, len(numericBounds))
	maps.Copy(bounds, numericBounds)
	for typ, format := range f.TypeFormats {
		if !knownAttrType(typ) {
			return nil, fmt.Errorf("%w: typeFormats: unknown type %q", ErrInvalidRuleSet, typ)
		}
		if format.Min == nil && format.Max == nil {
			continue
		}
		b, ok := bounds[typ]
		if !ok {
			return nil, fmt.Errorf("%w: typeFormats: %s is not numeric and cannot have min or max", ErrInvalidRuleSet, typ)
		}
		if format.Min != nil {
			b[0] = float64(*format.Min)
		}
		if format.Max != nil {
			b[1] = float64(*format.Max)
		}
		bounds[typ] = b
	}
	return bounds, nil
}

func (raw *rawElement) build(tag string, bounds map[string][2]float64) (*elementRule, error) {
	el := &elementRule{tag: tag, name: raw.Name, byKey: map[string]*attributeRule{}}
	for key, a := range raw.Attrib {
		if a == nil {
			return nil, fmt.Errorf("attribute %s: %w", key, errMissingRuleProp)
		}
		attr, err := a.build(key, bounds)
		if err != nil {
			return nil, fmt.Errorf("attribute %s: %w", key, err)
		}
		el.attrs = append(el.attrs, attr)
		el.byKey[key] = attr
	}
	slices.SortFunc(el.attrs, func(a, b *attributeRule) int { return strings.Compare(a.key, b.key) })
	if raw.Content != nil {
		el.content = map[string]contentRule{}
		for child, c := range raw.Content {
			el.content[child] = contentRule{min: c.Min.intOr(0), max: c.Max.intOr(-1)}
			el.contentTags = append(el.contentTags, child)
		}
		slices.Sort(el.contentTags)
	}
	return el, nil
}

var (
	errUnknownAttrType = errors.New("unknown type")
	errRuleNotForType  = errors.New("rule does not apply to the type")
	errMissingRuleProp = errors.New("missing property")
	errNotANumber      = errors.New("not a number")
)

func (a *rawAttribute) build(key string, bounds map[string][2]float64) (*attributeRule, error) {
	if !knownAttrType(a.Type) || a.Type == attrTypeUnknown {
		return nil, fmt.Errorf("%w %q", errUnknownAttrType, a.Type)
	}
	if a.Name == "" || a.Required == nil {
		return nil, fmt.Errorf("%w: name and required are mandatory", errMissingRuleProp)
	}
	attr := &attributeRule{
		key:       key,
		name:      a.Name,
		typ:       a.Type,
		required:  *a.Required,
		length:    a.Length.intOr(-1),
		maxLength: a.MaxLength.intOr(-1),
		maxBytes:  a.MaxBytes.intOr(-1),
		values:    a.Values,
		refs:      a.Ref,
	}
	b, numeric := bounds[a.Type]
	checks := []struct {
		set     bool
		name    string
		allowed bool
	}{
		{a.Min != nil || a.Max != nil, "min/max", numeric},
		{a.Length != nil || a.MaxLength != nil, "length/maxlength", a.Type == attrTypeString},
		{a.MaxBytes != nil, "maxbytes", a.Type == attrTypeHex},
		{a.Values != nil, "values", a.Type == attrTypeEnum},
		{a.Ref != nil, "ref", a.Type == attrTypeIDRef || a.Type == attrTypeOIDRef},
	}
	for _, c := range checks {
		if c.set && !c.allowed {
			return nil, fmt.Errorf("%w %s: %s", errRuleNotForType, a.Type, c.name)
		}
	}
	if a.Type == attrTypeEnum && a.Values == nil {
		return nil, fmt.Errorf("%w: enum needs values", errMissingRuleProp)
	}
	attr.min, attr.max = b[0], b[1]
	if a.Min != nil {
		attr.min = float64(*a.Min)
	}
	if a.Max != nil {
		attr.max = float64(*a.Max)
	}
	return attr, nil
}

func knownAttrType(typ string) bool {
	switch typ {
	case attrTypeString, attrTypeID, attrTypeIDRef, attrTypeOID, attrTypeOIDRef, attrTypeHex, attrTypeDDI,
		attrTypeLong, attrTypeULong, attrTypeUShort, attrTypeByte, attrTypeDouble, attrTypeDecimal,
		attrTypeDateTime, attrTypeEnum, attrTypeUnknown:
		return true
	}
	return false
}

package isoxml

import (
	"errors"
	"fmt"
	"strconv"
)

// DDI ranges that ISO 11783-11 reserves outside the data dictionary.
const (
	// DDIProprietaryFirst is the first manufacturer proprietary DDI.
	DDIProprietaryFirst uint16 = 0xE000
	// DDIProprietaryLast is the last manufacturer proprietary DDI.
	DDIProprietaryLast uint16 = 0xFFFE
	// DDIReserved is the reserved DDI 65535.
	DDIReserved uint16 = 0xFFFF
)

// ErrInvalidDDI is returned when a DDI attribute is not a hexadecimal
// number of at most four digits.
var ErrInvalidDDI = errors.New("invalid DDI")

// ParseDDI parses a DDI attribute such as "0043" or "DFFE".
func ParseDDI(s string) (uint16, error) {
	if s == "" || len(s) > 4 {
		return 0, fmt.Errorf("%w %q", ErrInvalidDDI, s)
	}
	v, err := strconv.ParseUint(s, 16, 16)
	if err != nil {
		return 0, fmt.Errorf("%w %q", ErrInvalidDDI, s)
	}
	return uint16(v), nil
}

// DDIKind tells where a DDIDefinition comes from.
type DDIKind string

const (
	DDIKindListed      DDIKind = "listed"      // an entry of the data dictionary
	DDIKindProprietary DDIKind = "proprietary" // a DDI in the manufacturer proprietary range
	DDIKindReserved    DDIKind = "reserved"    // the reserved DDI 65535
)

// DDIDefinition is what the ISO 11783-11 data dictionary says about a DDI.
type DDIDefinition struct {
	DDI  uint16
	Name string
	// Unit is the dictionary's unit symbol, for example "mm³/m²"; empty for
	// dimensionless or unknown units.
	Unit string
	// Resolution is the value of one raw unit in Unit, for example 0.01.
	// Zero means the dictionary states none.
	Resolution float64
	Kind       DDIKind
}

// DDILookup resolves DDIs to their dictionary entries. This library ships
// no dictionary data: the ISO 11783-11 dictionary is licensed by ISO, so
// callers implement DDILookup over the copy they are licensed to use.
type DDILookup interface {
	// LookupDDI returns the entry for ddi, or false when the dictionary does
	// not list it.
	LookupDDI(ddi uint16) (DDIDefinition, bool)
}

// DDILookupFunc adapts a function to the DDILookup interface.
type DDILookupFunc func(ddi uint16) (DDIDefinition, bool)

// LookupDDI calls f(ddi).
func (f DDILookupFunc) LookupDDI(ddi uint16) (DDIDefinition, bool) {
	return f(ddi)
}

// ResolveDDI describes ddi. DDIs in the proprietary range and the reserved
// DDI resolve without the dictionary, to "Proprietary DDI" and "Reserved"
// without a unit. Any other DDI is looked up in lookup, which may be nil.
func ResolveDDI(lookup DDILookup, ddi uint16) (DDIDefinition, bool) {
	switch {
	case ddi == DDIReserved:
		return DDIDefinition{DDI: ddi, Name: "Reserved", Kind: DDIKindReserved}, true
	case ddi >= DDIProprietaryFirst:
		return DDIDefinition{DDI: ddi, Name: "Proprietary DDI", Kind: DDIKindProprietary}, true
	case lookup == nil:
		return DDIDefinition{}, false
	}
	def, ok := lookup.LookupDDI(ddi)
	if !ok {
		return DDIDefinition{}, false
	}
	def.DDI = ddi
	if def.Kind == "" {
		def.Kind = DDIKindListed
	}
	return def, true
}

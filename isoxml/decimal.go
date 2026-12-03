package isoxml

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Decimal is an ISOXML xs:decimal attribute. xs:decimal forbids exponent
// notation, which Go's default float formatting emits for small magnitudes
// (a Scale of 0.00001 would otherwise marshal as "1e-05").
type Decimal float64

// Decimal9 is an xs:decimal attribute carrying an <xs:fractionDigits value="9"/>
// restriction. Every such attribute in ISO 11783-10 is a WGS84 coordinate in
// decimal degrees, where the ninth fraction digit is about 0.1 mm.
type Decimal9 float64

const decimal9FractionDigits = 9

func (d Decimal) MarshalText() ([]byte, error) {
	return formatDecimal(float64(d), -1)
}

func (d *Decimal) UnmarshalText(text []byte) error {
	f, err := parseDecimal(text)
	if err != nil {
		return err
	}
	*d = Decimal(f)
	return nil
}

func (d Decimal9) MarshalText() ([]byte, error) {
	return formatDecimal(float64(d), decimal9FractionDigits)
}

func (d *Decimal9) UnmarshalText(text []byte) error {
	f, err := parseDecimal(text)
	if err != nil {
		return err
	}
	*d = Decimal9(f)
	return nil
}

var (
	errNoDecimalRepresentation = errors.New("has no xs:decimal representation")
	errInvalidDecimal          = errors.New("isoxml: invalid xs:decimal")
)

// formatDecimal renders f in the plain notation xs:decimal requires. prec caps
// the fraction digits; -1 asks for the shortest form that parses back exactly.
func formatDecimal(f float64, prec int) ([]byte, error) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, fmt.Errorf("isoxml: %v %w", f, errNoDecimalRepresentation)
	}
	s := strconv.FormatFloat(f, 'f', prec, 64)
	if strings.ContainsRune(s, '.') {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return []byte(s), nil
}

// parseDecimal mirrors encoding/xml's own numeric handling, which maps an empty
// attribute value to zero rather than failing. The V4 XSD permits an empty
// PointNorth/PointEast.
func parseDecimal(text []byte) (float64, error) {
	s := strings.TrimSpace(string(text))
	if s == "" {
		return 0, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("%w %q", errInvalidDecimal, s)
	}
	return f, nil
}

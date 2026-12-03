package efdi

import (
	"fmt"
	"math"
	"strconv"
	"unicode/utf16"
)

// The helpers in this file reproduce the Java semantics that IO-Tool's
// converter relies on, so that the Go conversion gives the same output.

// javaDoubleToInt converts like Java's (int) cast: toward zero, saturating
// at the int range, and NaN to 0.
func javaDoubleToInt(f float64) int32 {
	switch {
	case math.IsNaN(f):
		return 0
	case f >= math.MaxInt32:
		return math.MaxInt32
	case f <= math.MinInt32:
		return math.MinInt32
	default:
		return int32(f)
	}
}

// javaParseInt parses s like the attribute classes of IO-Tool's ISOXML
// parser do with Integer.parseInt: a value that does not parse as an int
// reads as 0.
func javaParseInt(s string, base int) int32 {
	v, err := strconv.ParseInt(s, base, 32)
	if err != nil {
		return 0
	}
	return int32(v)
}

// javaUnsigned stores a Java int in an unsigned protobuf field, as
// protobuf-java does: the bits stay, so -1 becomes 4294967295.
func javaUnsigned(v int32) uint32 {
	return uint32(v) //nolint:gosec // G115: the bit-for-bit conversion is the point.
}

// javaIntValue returns v when it fits a Java int and 0 otherwise, as
// IntAttr reads an out-of-range attribute.
func javaIntValue(v int64) int32 {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0
	}
	return int32(v)
}

// javaEnumNumber parses an ISOXML enumeration attribute like IO-Tool's
// EnumAttr (Byte.parseByte): a value that does not parse reads as 0.
func javaEnumNumber(s string) int32 {
	v, err := strconv.ParseInt(s, 10, 8)
	if err != nil {
		return 0
	}
	return int32(v)
}

// Java's hashCode functions, for the de-duplication IO-Tool's writer does
// by hash.

func javaStringHash(s *string) int32 {
	if s == nil {
		return 0
	}
	var h int32
	for _, u := range utf16.Encode([]rune(*s)) {
		h = 31*h + int32(u)
	}
	return h
}

func javaDoubleHash(f float64) int32 {
	bits := math.Float64bits(f)
	if math.IsNaN(f) {
		bits = 0x7ff8000000000000 // Double.doubleToLongBits collapses every NaN to this.
	}
	return int32(bits ^ bits>>32) //nolint:gosec // G115: Java's Double.hashCode keeps the low 32 bits.
}

// javaObjectsHash is java.util.Objects.hash over element hashes.
func javaObjectsHash(hashes ...int32) int32 {
	h := int32(1)
	for _, e := range hashes {
		h = 31*h + e
	}
	return h
}

const maxFourDigitYear = 9999

// javaLocalDate formats a date as java.time.LocalDate.toString does.
func javaLocalDate(year, month, day int) string {
	var y string
	switch {
	case year > -1000 && year < 1000:
		if year < 0 {
			y = fmt.Sprintf("-%04d", -year)
		} else {
			y = fmt.Sprintf("%04d", year)
		}
	case year > maxFourDigitYear:
		y = "+" + strconv.Itoa(year)
	default:
		y = strconv.Itoa(year)
	}
	return fmt.Sprintf("%s-%02d-%02d", y, month, day)
}

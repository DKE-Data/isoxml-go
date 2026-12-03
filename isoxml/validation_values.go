package isoxml

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"
)

// The value parsers below accept what the Java parsers of IO-Tool's validator
// accept (Integer.parseInt, Double.parseDouble, OffsetDateTime.parse and
// LocalDateTime.parse), so that a value is invalid here exactly when it is
// invalid there. Only ASCII digits are accepted; Java also accepts other
// Unicode decimal digits.

// Arguments of parseJavaInt.
const (
	decimalBase = 10
	hexBase     = 16
	int8Bits    = 8
	int32Bits   = 32
	int64Bits   = 64
)

// parseJavaInt parses a decimal or hexadecimal integer with an optional sign
// that fits in bits bits.
func parseJavaInt(s string, base, bits int) (int64, bool) {
	v, err := strconv.ParseInt(s, base, bits)
	return v, err == nil
}

var javaFloatPattern = regexp.MustCompile(`^[+-]?(?:NaN|Infinity|(?:(?:[0-9]+\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?|` +
	`0[xX](?:[0-9a-fA-F]+\.?[0-9a-fA-F]*|\.[0-9a-fA-F]+)[pP][+-]?[0-9]+)[fFdD]?)$`)

// parseJavaFloat parses a floating-point number as Double.parseDouble does:
// surrounding whitespace, NaN, Infinity, hexadecimal notation and a type
// suffix are allowed. Values too large for float64 become infinite.
func parseJavaFloat(s string) (float64, bool) {
	s = strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
	if !javaFloatPattern.MatchString(s) {
		return 0, false
	}
	neg := strings.HasPrefix(s, "-")
	body := strings.TrimLeft(s, "+-")
	switch body {
	case "NaN":
		return math.NaN(), true
	case "Infinity":
		if neg {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	}
	s = strings.TrimRight(s, "fFdD")
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		if !errors.Is(err, strconv.ErrRange) {
			return 0, false
		}
	}
	return v, true
}

var javaDateTimePattern = regexp.MustCompile(`^(\d{4}|[+-]\d{5,9})-(\d{2})-(\d{2})[Tt](\d{2}):(\d{2})` +
	`(?::(\d{2})(?:\.\d{0,9})?)?` +
	`([Zz]|[+-](\d{2})(?::(\d{2})(?::(\d{2}))?)?)?$`)

// Bounds of the fields of a date-time value.
const (
	maxMonth        = 12
	maxHour         = 23
	maxMinute       = 59
	maxOffsetHours  = 18
	maxOffsetSecond = maxOffsetHours * 3600
)

// monthDays are the days of each month in a common year.
var monthDays = [...]int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

// validJavaDateTime reports whether s is an ISO 8601 local or offset
// date-time as java.time parses it: the seconds and the offset are optional,
// the fraction has at most nine digits, and dates must exist.
func validJavaDateTime(s string) bool {
	m := javaDateTimePattern.FindStringSubmatch(s)
	if m == nil {
		return false
	}
	year, err := strconv.Atoi(m[1])
	if err != nil {
		return false
	}
	month, day, hour, minute := atoi2(m[2]), atoi2(m[3]), atoi2(m[4]), atoi2(m[5])
	if month < 1 || month > maxMonth || day < 1 || day > daysIn(year, month) ||
		hour > maxHour || minute > maxMinute || (m[6] != "" && atoi2(m[6]) > maxMinute) {
		return false
	}
	if m[8] == "" {
		return true
	}
	oh, om, os := atoi2(m[8]), atoi2(m[9]), atoi2(m[10])
	return om <= maxMinute && os <= maxMinute && oh*3600+om*60+os <= maxOffsetSecond
}

// atoi2 parses up to two digits; an empty string is 0.
func atoi2(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

func daysIn(year, month int) int {
	leap := year%4 == 0 && (year%100 != 0 || year%400 == 0)
	if month == 2 && leap {
		return monthDays[1] + 1
	}
	return monthDays[month-1]
}

// validJavaHex reports whether s decodes as hexadecimal bytes, as
// commons-codec's Hex.decodeHex does, and returns the number of bytes.
func validJavaHex(s string) (int, bool) {
	if len(s)%2 != 0 {
		return 0, false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return 0, false
		}
	}
	return len(s) / 2, true
}

// javaLength is the length of s in UTF-16 code units, as String.length counts.
func javaLength(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

var idPattern = regexp.MustCompile(`^[A-Z]{3}-?\d{1,10}$`)

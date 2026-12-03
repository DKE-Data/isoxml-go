package isoxml

import (
	"errors"
	"fmt"
	"time"
)

// ErrNoTimezone is returned by parseISOXMLDateTime (and the StartTime / StopTime
// accessors that call it) when the raw xs:dateTime attribute carries no
// timezone information AND the caller did not supply a fallback Location.
//
// Per ISO 11783-10 §D.2 / §D.48, a timezone-less xs:dateTime is "local time of
// the producing system". That zone is not recorded anywhere in the file, so the
// reader cannot recover the true UTC instant without the caller committing to
// a Location. Returning this sentinel makes the ambiguity a hard failure
// rather than a silent ±14h mistranslation.
//
// Use errors.Is(err, isoxml.ErrNoTimezone) to detect it.
var ErrNoTimezone = errors.New("isoxml: xs:dateTime has no timezone and no fallback Location was supplied")

var errEmptyDateTime = errors.New("isoxml: empty xs:dateTime")

// Layout lists split by whether they require a trailing timezone.
var (
	isoxmlDateTimeTZLayouts = []string{
		time.RFC3339Nano, // "2006-01-02T15:04:05.999999999Z07:00"
		time.RFC3339,     // "2006-01-02T15:04:05Z07:00"
	}
	isoxmlDateTimeNoTZLayouts = []string{
		"2006-01-02T15:04:05",
		"2006-01-02T15:04:05.999999999",
	}
)

// parseISOXMLDateTime parses an xs:dateTime string as emitted by ISO 11783-10
// datasets. It handles the four real-world variants (UTC Zulu, explicit offset,
// no timezone, optional fractional seconds).
//
// Resolution rules:
//   - If the input carries a timezone (Z or ±hh:mm), it is parsed as-is and loc
//     is IGNORED. Callers can safely pass nil for timezone-bearing data.
//   - If the input carries no timezone and loc != nil, the value is interpreted
//     as local wall-clock time in loc (via time.ParseInLocation).
//   - If the input carries no timezone and loc == nil, ErrNoTimezone is returned.
//     This prevents the previous silent-UTC default from producing wrong
//     absolute instants for files recorded at any non-UTC local time.
//
// An empty input returns an explicit error (not a zero-value success); callers
// should check the raw field before invoking the accessor.
func parseISOXMLDateTime(s string, loc *time.Location) (time.Time, error) {
	if s == "" {
		return time.Time{}, errEmptyDateTime
	}
	for _, layout := range isoxmlDateTimeTZLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	if loc == nil {
		return time.Time{}, fmt.Errorf("%w: %q", ErrNoTimezone, s)
	}
	var lastErr error
	for _, layout := range isoxmlDateTimeNoTZLayouts {
		t, err := time.ParseInLocation(layout, s, loc)
		if err == nil {
			return t, nil
		}
		lastErr = err
	}
	return time.Time{}, fmt.Errorf("isoxml: cannot parse %q as xs:dateTime: %w", s, lastErr)
}

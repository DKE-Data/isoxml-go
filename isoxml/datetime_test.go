package isoxml

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Real-world TZ-bearing inputs parse regardless of the loc argument. We pass
// nil to prove loc is ignored on the TZ path.
func TestParseISOXMLDateTime_TZBearingIgnoresLocation(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  time.Time
	}{
		{
			name:  "utc zulu",
			input: "2025-11-06T08:10:37Z",
			want:  time.Date(2025, 11, 6, 8, 10, 37, 0, time.UTC),
		},
		{
			name:  "explicit offset",
			input: "2025-11-06T08:10:37+02:00",
			want:  time.Date(2025, 11, 6, 8, 10, 37, 0, time.FixedZone("", 2*3600)),
		},
		{
			name:  "fractional seconds zulu",
			input: "2025-11-06T08:10:37.123Z",
			want:  time.Date(2025, 11, 6, 8, 10, 37, 123000000, time.UTC),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseISOXMLDateTime(tc.input, nil)
			require.NoError(t, err)
			assert.True(t, got.Equal(tc.want), "got %s, want %s", got, tc.want)
		})
	}
}

// No-TZ input with no loc fallback must fail loudly with ErrNoTimezone so the
// caller is forced to commit to a Location. This is the deliberate design
// choice over Go's default-to-UTC behaviour.
func TestParseISOXMLDateTime_NoTZWithoutLocReturnsSentinel(t *testing.T) {
	_, err := parseISOXMLDateTime("2017-10-02T06:21:20", nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNoTimezone), "want ErrNoTimezone, got %v", err)
}

// No-TZ input with an explicit loc resolves against that loc. We verify both
// the wall-clock fields AND the resolved instant by comparing against a known
// fixed zone.
func TestParseISOXMLDateTime_NoTZWithLoc(t *testing.T) {
	zurichSummer := time.FixedZone("CEST", 2*3600)
	got, err := parseISOXMLDateTime("2017-10-02T06:21:20", zurichSummer)
	require.NoError(t, err)
	// Wall-clock values match the input.
	assert.Equal(t, 2017, got.Year())
	assert.Equal(t, time.October, got.Month())
	assert.Equal(t, 6, got.Hour())
	assert.Equal(t, 21, got.Minute())
	// Resolved UTC instant reflects the supplied offset: 06:21 CEST == 04:21 UTC.
	assert.Equal(t, 4, got.UTC().Hour())
}

// Passing time.UTC as loc is a valid opt-in — caller explicitly says "treat
// bare times as UTC". Produces a clean UTC instant.
func TestParseISOXMLDateTime_NoTZWithUTCLoc(t *testing.T) {
	got, err := parseISOXMLDateTime("2017-10-02T06:21:20", time.UTC)
	require.NoError(t, err)
	assert.Equal(t, time.UTC, got.Location())
	assert.Equal(t, time.Date(2017, 10, 2, 6, 21, 20, 0, time.UTC), got)
}

// No-TZ with fractional seconds and a loc.
func TestParseISOXMLDateTime_NoTZFractional(t *testing.T) {
	got, err := parseISOXMLDateTime("2017-10-02T06:21:20.456", time.UTC)
	require.NoError(t, err)
	assert.Equal(t, 456000000, got.Nanosecond())
}

func TestParseISOXMLDateTime_EmptyString(t *testing.T) {
	_, err := parseISOXMLDateTime("", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty xs:dateTime")
	// Empty is a separate error, not ErrNoTimezone — the value was never provided.
	assert.False(t, errors.Is(err, ErrNoTimezone))
}

func TestParseISOXMLDateTime_Malformed(t *testing.T) {
	// A malformed value with a loc still fails — it never gets far enough for
	// ErrNoTimezone to apply. Use loc so we go past the TZ-path too.
	_, err := parseISOXMLDateTime("not-a-datetime", time.UTC)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot parse")
	assert.False(t, errors.Is(err, ErrNoTimezone))
}

func TestParseISOXMLDateTime_DateOnlyRejected(t *testing.T) {
	// ISO 11783 xs:dateTime requires the time portion; a bare date is not valid.
	_, err := parseISOXMLDateTime("2025-11-06", time.UTC)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot parse")
}

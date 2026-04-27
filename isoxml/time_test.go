package isoxml

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// No-TZ Start/Stop with an explicit loc resolves as expected.
func TestTime_StartTimeAndStopTime_NoTZWithLoc(t *testing.T) {
	tm := &Time{
		Start: "2017-10-02T06:21:20",
		Stop:  "2017-10-02T07:00:00",
	}
	start, err := tm.StartTime(time.UTC)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2017, 10, 2, 6, 21, 20, 0, time.UTC), start)

	stop, err := tm.StopTime(time.UTC)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2017, 10, 2, 7, 0, 0, 0, time.UTC), stop)
}

// No-TZ Start with nil loc surfaces ErrNoTimezone.
func TestTime_StartTime_NoTZRequiresLoc(t *testing.T) {
	tm := &Time{Start: "2017-10-02T06:21:20"}
	_, err := tm.StartTime(nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNoTimezone))
}

func TestTime_StopTimeEmptyError(t *testing.T) {
	tm := &Time{Start: "2017-10-02T06:21:20"}
	_, err := tm.StopTime(time.UTC)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty xs:dateTime")
}

func TestTime_Elapsed(t *testing.T) {
	cases := []struct {
		name     string
		duration uint64
		want     time.Duration
	}{
		{"zero duration", 0, 0},
		{"nonzero duration", 120, 2 * time.Minute},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tm := &Time{Duration: tc.duration}
			assert.Equal(t, tc.want, tm.Elapsed())
		})
	}
}

func TestTime_IsFinite(t *testing.T) {
	cases := []struct {
		name string
		tm   *Time
		want bool
	}{
		{
			name: "stop set",
			tm:   &Time{Start: "2025-11-06T08:10:37Z", Stop: "2025-11-06T09:00:00Z"},
			want: true,
		},
		{
			name: "duration set",
			tm:   &Time{Start: "2025-11-06T08:10:37Z", Duration: 600},
			want: true,
		},
		{
			name: "neither set (open-ended)",
			tm:   &Time{Start: "2025-11-06T08:10:37Z"},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.tm.IsFinite())
		})
	}
}

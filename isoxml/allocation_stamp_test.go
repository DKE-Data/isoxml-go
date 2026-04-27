package isoxml

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TZ-bearing Start/Stop parse regardless of loc.
func TestAllocationStamp_StartTimeAndStopTime_TZBearing(t *testing.T) {
	s := &AllocationStamp{
		Start: "2025-11-06T08:10:37Z",
		Stop:  "2025-11-06T09:15:00Z",
	}
	start, err := s.StartTime(nil)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 11, 6, 8, 10, 37, 0, time.UTC), start)

	stop, err := s.StopTime(nil)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 11, 6, 9, 15, 0, 0, time.UTC), stop)
}

// No-TZ Start with nil loc surfaces ErrNoTimezone.
func TestAllocationStamp_StartTime_NoTZRequiresLoc(t *testing.T) {
	s := &AllocationStamp{Start: "2017-10-02T06:21:20"}
	_, err := s.StartTime(nil)
	require.Error(t, err)
	assert.True(t, errors.Is(err, ErrNoTimezone))
}

// No-TZ Start with an explicit loc succeeds and resolves to that zone.
func TestAllocationStamp_StartTime_NoTZWithLoc(t *testing.T) {
	s := &AllocationStamp{Start: "2017-10-02T06:21:20"}
	got, err := s.StartTime(time.UTC)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2017, 10, 2, 6, 21, 20, 0, time.UTC), got)
}

func TestAllocationStamp_StopTimeEmptyError(t *testing.T) {
	s := &AllocationStamp{Start: "2025-11-06T08:10:37Z"}
	_, err := s.StopTime(nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty xs:dateTime")
}

func TestAllocationStamp_Elapsed(t *testing.T) {
	cases := []struct {
		name     string
		duration uint64
		want     time.Duration
	}{
		{"zero duration", 0, 0},
		{"nonzero duration", 3600, time.Hour},
		{"odd seconds", 75, 75 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := &AllocationStamp{Duration: tc.duration}
			assert.Equal(t, tc.want, s.Elapsed())
		})
	}
}

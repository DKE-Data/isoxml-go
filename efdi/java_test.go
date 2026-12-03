package efdi

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestJavaDoubleToInt(t *testing.T) {
	assert.Equal(t, int32(0), javaDoubleToInt(math.NaN()))
	assert.Equal(t, int32(math.MaxInt32), javaDoubleToInt(3e9))
	assert.Equal(t, int32(math.MinInt32), javaDoubleToInt(math.Inf(-1)))
	assert.Equal(t, int32(-2), javaDoubleToInt(-2.9))
}

func TestJavaParsing(t *testing.T) {
	assert.Equal(t, int32(0), javaParseInt("x", 10))
	assert.Equal(t, int32(26), javaParseInt("1A", 16))
	assert.Equal(t, int32(0), javaIntValue(1<<31))
	assert.Equal(t, int32(-5), javaIntValue(-5))
	assert.Equal(t, int32(0), javaEnumNumber("200"))
	assert.Equal(t, int32(-1), javaEnumNumber("-1"))
}

// The expected hashes are what Java's String.hashCode, Double.hashCode and
// Objects.hash return.
func TestJavaHashes(t *testing.T) {
	s := func(v string) *string { return &v }
	assert.Equal(t, int32(0), javaStringHash(nil))
	assert.Equal(t, int32(2539776), javaStringHash(s("Rate")))
	assert.Equal(t, int32(1773055), javaStringHash(s("🚜"))) // UTF-16 surrogate pair: 0xD83D, 0xDE9C
	assert.Equal(t, int32(1071644672), javaDoubleHash(0.5))
	assert.Equal(t, int32(2146959360), javaDoubleHash(math.NaN()))
	assert.Equal(t, int32(994), javaObjectsHash(1, 2))
}

func TestJavaLocalDate(t *testing.T) {
	assert.Equal(t, "2026-03-09", javaLocalDate(2026, 3, 9))
	assert.Equal(t, "0099-01-01", javaLocalDate(99, 1, 1))
	assert.Equal(t, "-0005-01-01", javaLocalDate(-5, 1, 1))
	assert.Equal(t, "+10000-12-31", javaLocalDate(10000, 12, 31))
	assert.Equal(t, "-12345-01-01", javaLocalDate(-12345, 1, 1))
}

// javaGPSTime follows java.time.Duration from 1980-01-01T00:00:00Z.
func TestJavaGPSTime(t *testing.T) {
	got := javaGPSTime(gpsEpoch+86400+1, 999_999_999)
	assert.Equal(t, uint16(1), got.Days)
	assert.Equal(t, int32(1999), got.Milliseconds)

	// Before the epoch, days and milliseconds both round toward zero.
	got = javaGPSTime(gpsEpoch-86400-1, 500_000_000)
	assert.Equal(t, uint16(0xFFFF), got.Days)
	assert.Equal(t, int32(-500), got.Milliseconds)

	// Nanoseconds beyond a second carry over, as in Instant.ofEpochSecond.
	got = javaGPSTime(gpsEpoch, 1_500_000_000)
	assert.Equal(t, int32(1500), got.Milliseconds)
}

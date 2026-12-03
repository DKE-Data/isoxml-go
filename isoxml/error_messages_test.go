package isoxml

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Callers may match on these messages, so they are part of the behaviour the
// library keeps stable.
func TestErrorMessages(t *testing.T) {
	_, err := Decimal(math.NaN()).MarshalText()
	require.ErrorIs(t, err, errNoDecimalRepresentation)
	assert.EqualError(t, err, "isoxml: NaN has no xs:decimal representation")

	var d Decimal
	err = d.UnmarshalText([]byte("north"))
	require.ErrorIs(t, err, errInvalidDecimal)
	assert.EqualError(t, err, `isoxml: invalid xs:decimal "north"`)

	_, err = parseISOXMLDateTime("", nil)
	require.ErrorIs(t, err, errEmptyDateTime)
	assert.EqualError(t, err, "isoxml: empty xs:dateTime")

	_, err = ParseNAME("200280")
	require.ErrorIs(t, err, errNAMEHexLength)
	assert.EqualError(t, err, `isoxml: NAME hex must be 16 chars, got 6 ("200280")`)
}

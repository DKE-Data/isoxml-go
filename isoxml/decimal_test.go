package isoxml

import (
	"encoding/xml"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecimal9MarshalText(t *testing.T) {
	tests := []struct {
		name string
		in   Decimal9
		want string
	}{
		{"float noise beyond the facet", 53.028409900128224, "53.0284099"},
		{"longitude noise beyond the facet", 7.7908515951999995, "7.790851595"},
		{"negative latitude", -33.867487123456789, "-33.867487123"},
		{"zero", 0, "0"},
		{"negative zero", Decimal9(math.Copysign(0, -1)), "0"},
		{"integral value keeps no fraction part", 52, "52"},
		{"exactly nine fraction digits", 53.123456789, "53.123456789"},
		{"tenth fraction digit rounds up", 53.1234567896, "53.12345679"},
		{"below the facet resolution collapses to zero", 1e-12, "0"},
		{"magnitude that would otherwise use an exponent", 0.000000001, "0.000000001"},
		{"extreme longitude", -180, "-180"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.in.MarshalText()
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestDecimalMarshalText(t *testing.T) {
	tests := []struct {
		name string
		in   Decimal
		want string
	}{
		{"scale that Go would render as 1e-05", 0.00001, "0.00001"},
		{"smallest scale the XSD allows", 1e-09, "0.000000001"},
		{"largest scale the XSD allows", 1e8, "100000000"},
		{"zero", 0, "0"},
		{"negative", -12.5, "-12.5"},
		{"integral value keeps no fraction part", 1, "1"},
		{"precision beyond nine fraction digits is kept", 0.1234567890123, "0.1234567890123"},
		{"heading", 359.9, "359.9"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.in.MarshalText()
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestDecimalMarshalTextRejectsNonFinite(t *testing.T) {
	for _, f := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err := Decimal(f).MarshalText()
		assert.Error(t, err)

		_, err = Decimal9(f).MarshalText()
		assert.Error(t, err)
	}
}

func TestDecimalUnmarshalText(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    float64
		wantErr bool
	}{
		{name: "plain", in: "53.0284099", want: 53.0284099},
		{name: "negative", in: "-7.79085", want: -7.79085},
		{name: "surrounding whitespace", in: " 12.5 ", want: 12.5},
		{name: "empty value decodes as zero", in: "", want: 0},
		{name: "exponent form is accepted on input", in: "1e-05", want: 0.00001},
		{name: "not a number", in: "north", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d Decimal
			var d9 Decimal9
			err := d.UnmarshalText([]byte(tt.in))
			err9 := d9.UnmarshalText([]byte(tt.in))

			if tt.wantErr {
				assert.Error(t, err)
				assert.Error(t, err9)
				return
			}
			require.NoError(t, err)
			require.NoError(t, err9)
			assert.Equal(t, tt.want, float64(d))
			assert.Equal(t, tt.want, float64(d9))
		})
	}
}

// Marshalling a parsed value must reproduce it, and re-parsing that output must
// be a fixed point.
func TestDecimalRoundTripStability(t *testing.T) {
	tests := []struct {
		name string
		in   string
	}{
		{"coordinate at the facet limit", "53.123456789"},
		{"short coordinate", "7.79085"},
		{"negative coordinate", "-33.867487123"},
		{"integral coordinate", "52"},
		{"zero", "0"},
		{"smallest scale", "0.000000001"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d9 Decimal9
			require.NoError(t, d9.UnmarshalText([]byte(tt.in)))
			first, err := d9.MarshalText()
			require.NoError(t, err)
			assert.Equal(t, tt.in, string(first))

			var again Decimal9
			require.NoError(t, again.UnmarshalText(first))
			second, err := again.MarshalText()
			require.NoError(t, err)
			assert.Equal(t, string(first), string(second))
			assert.Equal(t, d9, again)
		})
	}
}

func TestPointCoordinateAttributesMarshal(t *testing.T) {
	p := &Point{
		PointType:  PointTypeOther,
		PointNorth: 53.028409900128224,
		PointEast:  7.7908515951999995,
	}

	out, err := xml.Marshal(p)
	require.NoError(t, err)
	assert.Equal(t, `<Point A="2" C="53.0284099" D="7.790851595"></Point>`, string(out))
}

func TestValuePresentationScaleMarshalsWithoutExponent(t *testing.T) {
	vpn := &ValuePresentation{
		ValuePresentationId: "VPN1",
		Scale:               0.00001,
		NumberOfDecimals:    5,
		UnitDesignator:      "t/ha",
	}

	out, err := xml.Marshal(vpn)
	require.NoError(t, err)
	assert.NotContains(t, string(out), "e-")
	assert.Contains(t, string(out), `C="0.00001"`)
}

func TestDeviceValuePresentationScaleMarshalsWithoutExponent(t *testing.T) {
	dvp := &DeviceValuePresentation{
		DeviceValuePresentationObjectId: 1,
		Scale:                           0.001,
	}

	out, err := xml.Marshal(dvp)
	require.NoError(t, err)
	assert.Contains(t, string(out), `C="0.001"`)
}

// The named types must not disturb which optional attributes omitempty drops.
func TestDecimalOmitEmpty(t *testing.T) {
	empty, err := xml.Marshal(&Position{PositionNorth: 53.1, PositionEast: 7.5, PositionStatus: PositionStatusGNSSFix})
	require.NoError(t, err)
	assert.NotContains(t, string(empty), `E=`)
	assert.NotContains(t, string(empty), `F=`)

	set, err := xml.Marshal(&Position{PositionNorth: 53.1, PositionEast: 7.5, PositionStatus: PositionStatusGNSSFix, PDOP: 1.5, HDOP: 0.9})
	require.NoError(t, err)
	assert.Contains(t, string(set), `E="1.5"`)
	assert.Contains(t, string(set), `F="0.9"`)

	gpn, err := xml.Marshal(&GuidancePattern{
		GuidancePatternId:                 "GPN1",
		GuidancePatternType:               GuidancePatternTypeAPlus,
		GuidancePatternHeading:            0,
		GuidancePatternHorizontalAccuracy: 0.025,
	})
	require.NoError(t, err)
	assert.NotContains(t, string(gpn), `G=`)
	assert.Contains(t, string(gpn), `J="0.025"`)
}

func TestPositionAndGridDecimalRoundTrip(t *testing.T) {
	data := `<PTN A="53.028409900128224" B="7.7908515951999995" D="4" E="1.5"/>`

	var ptn Position
	require.NoError(t, xml.Unmarshal([]byte(data), &ptn))
	assert.Equal(t, Decimal9(53.028409900128224), ptn.PositionNorth)
	assert.Equal(t, Decimal(1.5), ptn.PDOP)

	out, err := xml.Marshal(&ptn)
	require.NoError(t, err)
	assert.Contains(t, string(out), `A="53.0284099"`)
	assert.Contains(t, string(out), `B="7.790851595"`)

	var reparsed Position
	require.NoError(t, xml.Unmarshal(out, &reparsed))
	again, err := xml.Marshal(&reparsed)
	require.NoError(t, err)
	assert.Equal(t, string(out), string(again))
}

func TestGridMinimumPositionsMarshal(t *testing.T) {
	g := &Grid{
		GridMinimumNorthPosition: 53.028409900128224,
		GridMinimumEastPosition:  7.7908515951999995,
		GridCellNorthSize:        0.0001,
		GridCellEastSize:         0.0001,
		GridMaximumColumn:        10,
		GridMaximumRow:           10,
		Filename:                 "GRD00001",
		GridType:                 GridTypeType2,
	}

	out, err := xml.Marshal(g)
	require.NoError(t, err)
	assert.Contains(t, string(out), `A="53.0284099"`)
	assert.Contains(t, string(out), `B="7.790851595"`)
}

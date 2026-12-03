package isoxml_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/isoxml"
)

// fakeDictionary stands in for the ISO 11783-11 data dictionary, which
// this repository must not contain. Names, units and resolutions are
// invented; only the DDI numbers are real.
var fakeDictionary = isoxml.DDILookupFunc(func(ddi uint16) (isoxml.DDIDefinition, bool) {
	switch ddi {
	case 0x0043:
		return isoxml.DDIDefinition{Name: "Test width", Unit: "u1", Resolution: 0.5}, true
	case 0x0001:
		return isoxml.DDIDefinition{Name: "Test rate", Unit: "u2", Resolution: 0.25, Kind: isoxml.DDIKindListed}, true
	}
	return isoxml.DDIDefinition{}, false
})

func TestParseDDI(t *testing.T) {
	for in, want := range map[string]uint16{"0043": 0x43, "DFFE": 0xDFFE, "e001": 0xE001, "1": 1, "FFFF": 0xFFFF} {
		got, err := isoxml.ParseDDI(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
	for _, in := range []string{"", "10000", "XYZ", "-1", "+1"} {
		_, err := isoxml.ParseDDI(in)
		assert.ErrorIs(t, err, isoxml.ErrInvalidDDI, in)
	}
}

func TestResolveDDI(t *testing.T) {
	def, ok := isoxml.ResolveDDI(fakeDictionary, 0x0043)
	require.True(t, ok)
	assert.Equal(t, isoxml.DDIDefinition{DDI: 0x43, Name: "Test width", Unit: "u1", Resolution: 0.5, Kind: isoxml.DDIKindListed}, def)

	_, ok = isoxml.ResolveDDI(fakeDictionary, 0x0074)
	assert.False(t, ok)
	_, ok = isoxml.ResolveDDI(nil, 0x0043)
	assert.False(t, ok)

	for _, ddi := range []uint16{isoxml.DDIProprietaryFirst, 0xE001, isoxml.DDIProprietaryLast} {
		def, ok = isoxml.ResolveDDI(nil, ddi)
		require.True(t, ok)
		assert.Equal(t, isoxml.DDIDefinition{DDI: ddi, Name: "Proprietary DDI", Kind: isoxml.DDIKindProprietary}, def)
	}
	def, ok = isoxml.ResolveDDI(fakeDictionary, isoxml.DDIReserved)
	require.True(t, ok)
	assert.Equal(t, isoxml.DDIDefinition{DDI: 0xFFFF, Name: "Reserved", Kind: isoxml.DDIKindReserved}, def)
}

func TestScalingOf(t *testing.T) {
	assert.Equal(t, isoxml.IdentityScaling(), isoxml.ScalingOf(nil))
	assert.Equal(t, isoxml.ValueScaling{Offset: -100, Scale: 0.01, NumberOfDecimals: 1, Unit: "l/ha"},
		isoxml.ScalingOf(&isoxml.DeviceValuePresentation{Offset: -100, Scale: 0.01, NumberOfDecimals: 1, UnitDesignator: " l/ha "}))
	assert.Equal(t, 1.0, isoxml.ScalingOf(&isoxml.DeviceValuePresentation{}).Scale, "a missing scale counts as 1")

	s := isoxml.ValueScaling{Offset: 250, Scale: 0.000277778}
	assert.Equal(t, 0.067500054, s.Apply(-7))
	assert.Equal(t, 5.0, isoxml.IdentityScaling().Apply(5))
}

func TestDescribeDataLogValue(t *testing.T) {
	set, err := isoxml.ReadTaskDataSetDir(filepath.Join(fixtureRoot, "synthetic-timelog"))
	require.NoError(t, err)
	td := set.TaskData
	dvc := td.Device[0]

	rate, err := td.DescribeDataLogValue(&isoxml.DataLogValue{ProcessDataDDI: "0001", DeviceElementIdRef: "DET-1"}, fakeDictionary)
	require.NoError(t, err)
	assert.Same(t, dvc, rate.Device)
	assert.Same(t, dvc.DeviceElement[0], rate.DeviceElement)
	assert.Same(t, dvc.DeviceProcessData[1], rate.ProcessData)
	assert.Nil(t, rate.Property)
	assert.Same(t, dvc.DeviceValuePresentation[1], rate.ValuePresentation)
	assert.Equal(t, "Setpoint Rate", rate.Designator)
	assert.Equal(t, isoxml.ValueScaling{Offset: -100, Scale: 0.01, NumberOfDecimals: 1, Unit: "l/ha"}, rate.Scaling)
	require.NotNil(t, rate.Definition)
	assert.Equal(t, "Test rate", rate.Definition.Name)

	// No DPD for the DDI: the DPT the element references describes it.
	offset, err := td.DescribeDataLogValue(&isoxml.DataLogValue{ProcessDataDDI: "0086", DeviceElementIdRef: "DET-1"}, fakeDictionary)
	require.NoError(t, err)
	assert.Nil(t, offset.ProcessData)
	assert.Same(t, dvc.DeviceProperty[0], offset.Property)
	assert.Equal(t, "X Offset", offset.Designator)
	assert.Equal(t, "m", offset.Scaling.Unit)
	assert.Nil(t, offset.Definition)

	proprietary, err := td.DescribeDataLogValue(&isoxml.DataLogValue{ProcessDataDDI: "E001", DeviceElementIdRef: "DET-1"}, nil)
	require.NoError(t, err)
	require.NotNil(t, proprietary.Definition)
	assert.Equal(t, isoxml.DDIKindProprietary, proprietary.Definition.Kind)

	missing, err := td.DescribeDataLogValue(&isoxml.DataLogValue{ProcessDataDDI: "0043", DeviceElementIdRef: "DET-9"}, fakeDictionary)
	require.NoError(t, err)
	assert.Nil(t, missing.DeviceElement)
	assert.Nil(t, missing.Device)
	assert.Equal(t, isoxml.IdentityScaling(), missing.Scaling)
	require.NotNil(t, missing.Definition)

	unreferenced, err := td.DescribeDataLogValue(&isoxml.DataLogValue{ProcessDataDDI: "0074", DeviceElementIdRef: "DET-1"}, nil)
	require.NoError(t, err)
	assert.NotNil(t, unreferenced.DeviceElement)
	assert.Nil(t, unreferenced.ProcessData)
	assert.Nil(t, unreferenced.Property)
	assert.Empty(t, unreferenced.Designator)
	assert.Equal(t, isoxml.IdentityScaling(), unreferenced.Scaling)

	_, err = td.DescribeDataLogValue(&isoxml.DataLogValue{ProcessDataDDI: "XYZ", DeviceElementIdRef: "DET-1"}, nil)
	assert.ErrorIs(t, err, isoxml.ErrInvalidDDI)
}

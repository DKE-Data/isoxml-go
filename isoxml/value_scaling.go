package isoxml

import (
	"strings"
)

// ValueScaling turns a raw process data value into a display value, as a
// DeviceValuePresentation (DVP) describes it.
type ValueScaling struct {
	Offset int64
	Scale  float64
	// NumberOfDecimals is the number of decimals to display. Apply does not
	// round.
	NumberOfDecimals uint8
	// Unit is the DVP's unit designator, for example "kg/ha".
	Unit string
}

// IdentityScaling returns the scaling that leaves raw values as they are.
// It applies when a value has no DVP.
func IdentityScaling() ValueScaling {
	return ValueScaling{Scale: 1}
}

// ScalingOf returns the scaling dvp describes, or IdentityScaling when dvp
// is nil. A Scale of zero, which is what a missing C attribute unmarshals
// to, counts as 1, as in IO-Tool. An explicit C="0" also counts as 1,
// where IO-Tool would scale every value to 0.
func ScalingOf(dvp *DeviceValuePresentation) ValueScaling {
	if dvp == nil {
		return IdentityScaling()
	}
	scale := float64(dvp.Scale)
	if scale == 0 {
		scale = 1
	}
	return ValueScaling{
		Offset:           dvp.Offset,
		Scale:            scale,
		NumberOfDecimals: dvp.NumberOfDecimals,
		Unit:             strings.TrimSpace(dvp.UnitDesignator),
	}
}

// Apply returns (raw + Offset) * Scale, in float64 arithmetic like
// IO-Tool's Java code, so the results are bit-identical.
func (s ValueScaling) Apply(raw int64) float64 {
	return float64(raw+s.Offset) * s.Scale
}

// DataLogValueSource is what a task data set says about the values of one
// DataLogValue column: the device element that logs it, the device object
// that describes it, and how to scale it.
type DataLogValueSource struct {
	DDI uint16
	// Device and DeviceElement are nil when the DLV's DeviceElementIdRef
	// names no device element.
	Device        *Device
	DeviceElement *DeviceElement
	// ProcessData is the DPD the device element references for the DDI.
	// When there is none, Property is the first DPT it references for the
	// DDI. Both are nil when the device element references neither.
	ProcessData *DeviceProcessData
	Property    *DeviceProperty
	// ValuePresentation is the DVP of ProcessData or Property, or nil.
	ValuePresentation *DeviceValuePresentation
	// Scaling is ScalingOf(ValuePresentation).
	Scaling ValueScaling
	// Designator is the designator of ProcessData or Property, trimmed.
	Designator string
	// Definition is the data dictionary entry for DDI, or nil when the
	// DDILookup passed to DescribeDataLogValue does not list it.
	Definition *DDIDefinition
}

// DescribeDataLogValue resolves a DLV of a time log header against the
// devices of td: DLV → DET → DOR → DPD (or DPT) → DVP, as IO-Tool does for
// its telemetry map. lookup may be nil; DDI names, units and resolutions
// come only from it, since this library ships no data dictionary.
func (td *ISO11783TaskData) DescribeDataLogValue(dlv *DataLogValue, lookup DDILookup) (*DataLogValueSource, error) {
	ddi, err := ParseDDI(dlv.ProcessDataDDI)
	if err != nil {
		return nil, err
	}
	src := &DataLogValueSource{DDI: ddi, Scaling: IdentityScaling()}
	if def, ok := ResolveDDI(lookup, ddi); ok {
		src.Definition = &def
	}
	src.Device, src.DeviceElement = td.findDeviceElement(dlv.DeviceElementIdRef)
	if src.DeviceElement == nil {
		return src, nil
	}
	var dvpID uint16
	src.ProcessData, src.Property = findDeviceObject(src.Device, src.DeviceElement, ddi)
	switch {
	case src.ProcessData != nil:
		src.Designator = src.ProcessData.DeviceProcessDataDesignator
		dvpID = src.ProcessData.DeviceValuePresentationObjectId
	case src.Property != nil:
		src.Designator = src.Property.DevicePropertyDesignator
		dvpID = src.Property.DeviceValuePresentationObjectId
	}
	src.Designator = strings.TrimSpace(src.Designator)
	if dvpID != 0 {
		for _, dvp := range src.Device.DeviceValuePresentation {
			if dvp.DeviceValuePresentationObjectId == dvpID {
				src.ValuePresentation = dvp
				break
			}
		}
	}
	src.Scaling = ScalingOf(src.ValuePresentation)
	return src, nil
}

func (td *ISO11783TaskData) findDeviceElement(id string) (*Device, *DeviceElement) {
	for _, dvc := range td.Device {
		for _, det := range dvc.DeviceElement {
			if det.DeviceElementId == id {
				return dvc, det
			}
		}
	}
	return nil, nil
}

// findDeviceObject returns the first DPD for ddi that det references, or,
// when there is none, the first such DPT.
func findDeviceObject(dvc *Device, det *DeviceElement, ddi uint16) (*DeviceProcessData, *DeviceProperty) {
	var property *DeviceProperty
	for _, dor := range det.DeviceObjectReference {
		for _, dpd := range dvc.DeviceProcessData {
			if dpd.DeviceProcessDataObjectId == dor.DeviceObjectId && ddiEquals(dpd.DeviceProcessDataDDI, ddi) {
				return dpd, nil
			}
		}
		if property != nil {
			continue
		}
		for _, dpt := range dvc.DeviceProperty {
			if dpt.DevicePropertyObjectId == dor.DeviceObjectId && ddiEquals(dpt.DevicePropertyDDI, ddi) {
				property = dpt
				break
			}
		}
	}
	return nil, property
}

func ddiEquals(s string, ddi uint16) bool {
	v, err := ParseDDI(s)
	return err == nil && v == ddi
}

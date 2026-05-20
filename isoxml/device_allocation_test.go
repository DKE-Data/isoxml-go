package isoxml

import "testing"

func TestDeviceAllocation_Matches_ExactValueEmptyMask(t *testing.T) {
	tractor := NAME{
		IndustryGroup: NAMEIndustryAgriculturalAndForestry,
		VehicleSystem: NAMEVSTractor,
		Function:      NAMEFunctionPrimaryECU,
	}
	other := NAME{
		IndustryGroup: NAMEIndustryAgriculturalAndForestry,
		VehicleSystem: NAMEVSSprayers,
		Function:      NAMEFunctionPrimaryECU,
	}
	d := &DeviceAllocation{ClientNAMEValue: tractor.EncodeHex()}
	if !d.Matches(tractor) {
		t.Errorf("empty mask: exact NAME should match")
	}
	if d.Matches(other) {
		t.Errorf("empty mask: non-matching NAME should not match")
	}
}

func TestDeviceAllocation_Matches_IndustryGroupVehicleSystemMask(t *testing.T) {
	// "Any agricultural tractor", regardless of manufacturer / identity.
	d := &DeviceAllocation{
		ClientNAMEValue: NAME{
			IndustryGroup: NAMEIndustryAgriculturalAndForestry,
			VehicleSystem: NAMEVSTractor,
		}.EncodeHex(),
		ClientNAMEMask: NAMEMask{IndustryGroup: true, VehicleSystem: true}.EncodeHex(),
	}
	tractorA := NAME{
		IndustryGroup:    NAMEIndustryAgriculturalAndForestry,
		VehicleSystem:    NAMEVSTractor,
		Function:         NAMEFunctionPrimaryECU,
		ManufacturerCode: 100,
		IdentityNumber:   42,
	}
	tractorB := NAME{
		IndustryGroup:    NAMEIndustryAgriculturalAndForestry,
		VehicleSystem:    NAMEVSTractor,
		ManufacturerCode: 999,
		IdentityNumber:   7,
	}
	sprayer := NAME{
		IndustryGroup: NAMEIndustryAgriculturalAndForestry,
		VehicleSystem: NAMEVSSprayers,
	}
	if !d.Matches(tractorA) {
		t.Errorf("tractorA should match")
	}
	if !d.Matches(tractorB) {
		t.Errorf("tractorB should match")
	}
	if d.Matches(sprayer) {
		t.Errorf("sprayer should not match a tractor-only mask")
	}
}

func TestDeviceAllocation_ClientNAMEParsed(t *testing.T) {
	d := &DeviceAllocation{
		ClientNAMEValue: "2002800000000000",
		ClientNAMEMask:  "70FEFF0000000000",
	}
	v, err := d.ClientNAMEValueParsed()
	if err != nil {
		t.Fatalf("ClientNAMEValueParsed: %v", err)
	}
	if v.IndustryGroup != NAMEIndustryAgriculturalAndForestry || v.VehicleSystem != NAMEVSTractor || v.Function != NAMEFunctionPrimaryECU {
		t.Errorf("unexpected parsed value: %+v", v)
	}
	m, err := d.ClientNAMEMaskParsed()
	if err != nil {
		t.Fatalf("ClientNAMEMaskParsed: %v", err)
	}
	if !m.IndustryGroup || !m.VehicleSystem || !m.Function {
		t.Errorf("expected IG+VS+F relevant in mask: %+v", m)
	}
	if m.ManufacturerCode || m.IdentityNumber {
		t.Errorf("did not expect manufacturer/identity bits in mask: %+v", m)
	}
}

func TestDeviceAllocation_ClientNAMEMaskParsed_Empty(t *testing.T) {
	d := &DeviceAllocation{ClientNAMEValue: "2002800000000000"}
	m, err := d.ClientNAMEMaskParsed()
	if err != nil {
		t.Fatalf("empty mask: %v", err)
	}
	if (m != NAMEMask{}) {
		t.Errorf("empty mask string should yield zero NAMEMask, got %+v", m)
	}
}

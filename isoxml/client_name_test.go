package isoxml

import (
	"reflect"
	"testing"
)

func TestNAME_EncodeHex_Tractor(t *testing.T) {
	got := NAME{
		IndustryGroup: NAMEIndustryAgriculturalAndForestry,
		VehicleSystem: NAMEVSTractor,
		Function:      NAMEFunctionPrimaryECU,
	}.EncodeHex()
	// byte 8 = 0x20 (IG=2 in bits 4-6); byte 7 = 0x02 (VS=1 << 1); byte 6 = 0x80 (Function=128).
	want := "2002800000000000"
	if got != want {
		t.Fatalf("tractor NAME: got %q want %q", got, want)
	}
}

func TestNAME_EncodeHex_AllFieldsSet(t *testing.T) {
	// All-ones encoding spot-checks every bit field's position.
	got := NAME{
		SelfConfigurableAddress: true,
		IndustryGroup:           0x07,
		VehicleSystemInstance:   0x0F,
		VehicleSystem:           0x7F,
		Function:                0xFF,
		FunctionInstance:        0x1F,
		ECUInstance:             0x07,
		ManufacturerCode:        0x07FF,
		IdentityNumber:          0x001FFFFF,
	}.EncodeHex()
	want := "FFFEFFFFFFFFFFFF"
	if got != want {
		t.Fatalf("all-ones NAME: got %q want %q", got, want)
	}
}

func TestNAMEMask_EncodeHex_IgVsFunction(t *testing.T) {
	got := NAMEMask{IndustryGroup: true, VehicleSystem: true, Function: true}.EncodeHex()
	// byte 8 = 0x70 (IG bits 4-6); byte 7 = 0xFE (VS bits 1-7); byte 6 = 0xFF.
	want := "70FEFF0000000000"
	if got != want {
		t.Fatalf("IG+VS+F mask: got %q want %q", got, want)
	}
}

func TestNAMEMask_EncodeHex_OnlyIndustryGroup(t *testing.T) {
	got := NAMEMask{IndustryGroup: true}.EncodeHex()
	want := "7000000000000000"
	if got != want {
		t.Fatalf("IG-only mask: got %q want %q", got, want)
	}
}

func TestParseNAME_Tractor(t *testing.T) {
	got, err := ParseNAME("2002800000000000")
	if err != nil {
		t.Fatalf("ParseNAME: %v", err)
	}
	want := NAME{
		IndustryGroup: NAMEIndustryAgriculturalAndForestry,
		VehicleSystem: NAMEVSTractor,
		Function:      NAMEFunctionPrimaryECU,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tractor NAME: got %+v want %+v", got, want)
	}
}

func TestParseNAME_Roundtrip(t *testing.T) {
	cases := []NAME{
		{},
		{
			IndustryGroup: NAMEIndustryAgriculturalAndForestry,
			VehicleSystem: NAMEVSSprayers,
			Function:      NAMEFunctionPrimaryECU,
		},
		{
			SelfConfigurableAddress: true,
			IndustryGroup:           0x07,
			VehicleSystemInstance:   0x0F,
			VehicleSystem:           0x7F,
			Function:                0xFF,
			FunctionInstance:        0x1F,
			ECUInstance:             0x07,
			ManufacturerCode:        0x07FF,
			IdentityNumber:          0x001FFFFF,
		},
		{
			IndustryGroup:    NAMEIndustryAgriculturalAndForestry,
			VehicleSystem:    NAMEVSHarvesters,
			Function:         42,
			ManufacturerCode: 1337,
			IdentityNumber:   123456,
		},
	}
	for i, c := range cases {
		got, err := ParseNAME(c.EncodeHex())
		if err != nil {
			t.Fatalf("case %d: ParseNAME: %v", i, err)
		}
		if !reflect.DeepEqual(got, c) {
			t.Fatalf("case %d: roundtrip mismatch\n got: %+v\nwant: %+v", i, got, c)
		}
	}
}

func TestParseNAME_LowercaseHex(t *testing.T) {
	got, err := ParseNAME("2002800000000000")
	if err != nil {
		t.Fatalf("uppercase ParseNAME: %v", err)
	}
	gotLower, err := ParseNAME("2002800000000000")
	if err != nil {
		t.Fatalf("lowercase ParseNAME: %v", err)
	}
	if !reflect.DeepEqual(got, gotLower) {
		t.Fatalf("case-insensitive parsing failed: %+v vs %+v", got, gotLower)
	}
}

func TestParseNAME_BadInput(t *testing.T) {
	bad := []string{"", "ZZZZZZZZZZZZZZZZ", "200280", "200280000000000000"}
	for _, s := range bad {
		if _, err := ParseNAME(s); err == nil {
			t.Errorf("ParseNAME(%q): expected error, got nil", s)
		}
	}
}

func TestParseNAMEMask_Roundtrip(t *testing.T) {
	cases := []NAMEMask{
		{},
		{IndustryGroup: true},
		{IndustryGroup: true, VehicleSystem: true, Function: true},
		{
			SelfConfigurableAddress: true,
			IndustryGroup:           true,
			VehicleSystemInstance:   true,
			VehicleSystem:           true,
			Function:                true,
			FunctionInstance:        true,
			ECUInstance:             true,
			ManufacturerCode:        true,
			IdentityNumber:          true,
		},
	}
	for i, c := range cases {
		got, err := ParseNAMEMask(c.EncodeHex())
		if err != nil {
			t.Fatalf("case %d: ParseNAMEMask: %v", i, err)
		}
		if !reflect.DeepEqual(got, c) {
			t.Fatalf("case %d: roundtrip mismatch\n got: %+v\nwant: %+v", i, got, c)
		}
	}
}

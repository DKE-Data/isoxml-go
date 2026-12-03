package isoxml

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// NAMEIndustryGroup is the 3-bit Industry Group code (bits 60-62 of the
// CAN-bus NAME field) per ISO 11783-5 / SAE J1939-81.
type NAMEIndustryGroup uint8

// NAMEVehicleSystem is the 7-bit Vehicle System code (bits 49-55 of the
// CAN-bus NAME field). Values are interpreted within an Industry Group;
// the constants below are for Industry Group 2 (Agricultural & Forestry).
type NAMEVehicleSystem uint8

// NAMEFunction is the 8-bit Function code (bits 40-47 of the CAN-bus NAME
// field). Values are interpreted within an Industry Group + Vehicle System
// combination per ISO 11783-1 / SAE J1939-71.
type NAMEFunction uint8

// NAME is the 8-byte ISO 11783-5 / SAE J1939-81 NAME field used in ISOXML's
// ClientNAME (DVC.D), ClientNAMEValue (DAN.A, CAT.A) and similar attributes.
// It identifies a CAN-bus control function (CF): industry, vehicle system,
// function, instance counters, manufacturer and identity number.
//
// Bit layout on the CAN bus (bit 63 = MSB, bit 0 = LSB):
//
//	bit 63        SelfConfigurableAddress (1)
//	bits 60-62    IndustryGroup (3)
//	bits 56-59    VehicleSystemInstance (4)
//	bits 49-55    VehicleSystem (7)
//	bit 48        reserved (always 0)
//	bits 40-47    Function (8)
//	bits 35-39    FunctionInstance (5)
//	bits 32-34    ECUInstance (3)
//	bits 21-31    ManufacturerCode (11)
//	bits 0-20     IdentityNumber (21)
type NAME struct {
	SelfConfigurableAddress bool
	IndustryGroup           NAMEIndustryGroup
	VehicleSystemInstance   uint8
	VehicleSystem           NAMEVehicleSystem
	Function                NAMEFunction
	FunctionInstance        uint8
	ECUInstance             uint8
	ManufacturerCode        uint16
	IdentityNumber          uint32
}

// EncodeHex serialises the NAME as a 16-char uppercase hex string in the
// byte order ISOXML's xs:hexBinary uses: leftmost two chars are byte 8
// (CAN-MSB), rightmost two chars are byte 1 (CAN-LSB).
func (n NAME) EncodeHex() string {
	var b [8]byte
	// byte 8 (idx 0): AAC | IG | VSInstance
	b[0] = (n.VehicleSystemInstance & 0x0F) | ((uint8(n.IndustryGroup) & 0x07) << 4)
	if n.SelfConfigurableAddress {
		b[0] |= 0x80
	}
	// byte 7 (idx 1): VS in bits 1-7, reserved bit 0
	b[1] = (uint8(n.VehicleSystem) & 0x7F) << 1
	// byte 6 (idx 2): Function
	b[2] = uint8(n.Function)
	// byte 5 (idx 3): FunctionInstance | ECUInstance
	b[3] = (n.ECUInstance & 0x07) | ((n.FunctionInstance & 0x1F) << 3)
	mfr := n.ManufacturerCode & 0x07FF
	idn := n.IdentityNumber & 0x001FFFFF
	// byte 4 (idx 4): Mfr bits 3-10
	b[4] = byte(mfr >> 3)
	// byte 3 (idx 5): Mfr bits 0-2 in upper 3, Identity bits 16-20 in lower 5
	b[5] = byte((mfr&0x07)<<5) | byte((idn>>16)&0x1F)
	// byte 2 (idx 6): Identity bits 8-15
	b[6] = byte((idn >> 8) & 0xFF)
	// byte 1 (idx 7): Identity bits 0-7
	b[7] = byte(idn & 0xFF)
	return strings.ToUpper(hex.EncodeToString(b[:]))
}

// ParseNAME decodes a 16-char hex string from a ClientNAME / ClientNAMEValue
// attribute into a structured NAME, using the same byte ordering as
// NAME.EncodeHex (leftmost two chars = byte 8 / CAN-MSB).
func ParseNAME(s string) (NAME, error) {
	b, err := decodeNAMEHex(s)
	if err != nil {
		return NAME{}, err
	}
	return decodeNAMEBytes(b), nil
}

var errNAMEHexLength = errors.New("isoxml: NAME hex must be 16 chars")

func decodeNAMEHex(s string) ([8]byte, error) {
	var b [8]byte
	if len(s) != 16 {
		return b, fmt.Errorf("%w, got %d (%q)", errNAMEHexLength, len(s), s)
	}
	raw, err := hex.DecodeString(s)
	if err != nil {
		return b, fmt.Errorf("isoxml: NAME hex decode: %w", err)
	}
	copy(b[:], raw)
	return b, nil
}

func decodeNAMEBytes(b [8]byte) NAME {
	mfr := (uint16(b[4]) << 3) | (uint16(b[5]) >> 5)
	idn := (uint32(b[5]&0x1F) << 16) | (uint32(b[6]) << 8) | uint32(b[7])
	return NAME{
		SelfConfigurableAddress: b[0]&0x80 != 0,
		IndustryGroup:           NAMEIndustryGroup((b[0] >> 4) & 0x07),
		VehicleSystemInstance:   b[0] & 0x0F,
		VehicleSystem:           NAMEVehicleSystem((b[1] >> 1) & 0x7F),
		Function:                NAMEFunction(b[2]),
		FunctionInstance:        (b[3] >> 3) & 0x1F,
		ECUInstance:             b[3] & 0x07,
		ManufacturerCode:        mfr & 0x07FF,
		IdentityNumber:          idn & 0x001FFFFF,
	}
}

// NAMEMask is the bit-mask companion to NAME used in ClientNAMEMask (DAN.B,
// CAT.B). Each bool says "this NAME field must match" — there's no per-bit
// granularity; a field is either entirely relevant or entirely don't-care.
type NAMEMask struct {
	SelfConfigurableAddress bool
	IndustryGroup           bool
	VehicleSystemInstance   bool
	VehicleSystem           bool
	Function                bool
	FunctionInstance        bool
	ECUInstance             bool
	ManufacturerCode        bool
	IdentityNumber          bool
}

// EncodeHex serialises the NAMEMask by setting every bit of each NAME field
// the caller flagged relevant, then routing through NAME.EncodeHex so the
// byte ordering matches exactly.
func (m NAMEMask) EncodeHex() string {
	n := NAME{SelfConfigurableAddress: m.SelfConfigurableAddress}
	if m.IndustryGroup {
		n.IndustryGroup = 0x07
	}
	if m.VehicleSystemInstance {
		n.VehicleSystemInstance = 0x0F
	}
	if m.VehicleSystem {
		n.VehicleSystem = 0x7F
	}
	if m.Function {
		n.Function = 0xFF
	}
	if m.FunctionInstance {
		n.FunctionInstance = 0x1F
	}
	if m.ECUInstance {
		n.ECUInstance = 0x07
	}
	if m.ManufacturerCode {
		n.ManufacturerCode = 0x07FF
	}
	if m.IdentityNumber {
		n.IdentityNumber = 0x001FFFFF
	}
	return n.EncodeHex()
}

// ParseNAMEMask decodes a 16-char hex string from a ClientNAMEMask attribute.
// A field is marked relevant whenever any of its bits are set in the mask;
// masks produced by NAMEMask.EncodeHex roundtrip exactly through ParseNAMEMask.
func ParseNAMEMask(s string) (NAMEMask, error) {
	b, err := decodeNAMEHex(s)
	if err != nil {
		return NAMEMask{}, err
	}
	n := decodeNAMEBytes(b)
	return NAMEMask{
		SelfConfigurableAddress: n.SelfConfigurableAddress,
		IndustryGroup:           n.IndustryGroup != 0,
		VehicleSystemInstance:   n.VehicleSystemInstance != 0,
		VehicleSystem:           n.VehicleSystem != 0,
		Function:                n.Function != 0,
		FunctionInstance:        n.FunctionInstance != 0,
		ECUInstance:             n.ECUInstance != 0,
		ManufacturerCode:        n.ManufacturerCode != 0,
		IdentityNumber:          n.IdentityNumber != 0,
	}, nil
}

// Industry Group values per ISO 11783-5 / SAE J1939-81 NAME field.
const (
	NAMEIndustryGlobal                  NAMEIndustryGroup = 0
	NAMEIndustryOnHighway               NAMEIndustryGroup = 1
	NAMEIndustryAgriculturalAndForestry NAMEIndustryGroup = 2
	NAMEIndustryConstruction            NAMEIndustryGroup = 3
	NAMEIndustryMarine                  NAMEIndustryGroup = 4
	NAMEIndustryIndustrialProcess       NAMEIndustryGroup = 5
)

// Vehicle System values within Industry Group 2 (Agricultural & Forestry),
// per ISO 11783-1 / SAE J1939-71. These are the broad equipment classes
// ISOXML's ClientNAME etc. patterns against. Add more as needed.
const (
	NAMEVSAgNonSpecific      NAMEVehicleSystem = 0
	NAMEVSTractor            NAMEVehicleSystem = 1
	NAMEVSTillage            NAMEVehicleSystem = 2
	NAMEVSSecondaryTillage   NAMEVehicleSystem = 3
	NAMEVSPlantersSeeders    NAMEVehicleSystem = 4
	NAMEVSFertilizers        NAMEVehicleSystem = 5
	NAMEVSSprayers           NAMEVehicleSystem = 6
	NAMEVSHarvesters         NAMEVehicleSystem = 7
	NAMEVSRootHarvesters     NAMEVehicleSystem = 8
	NAMEVSForage             NAMEVehicleSystem = 9
	NAMEVSIrrigation         NAMEVehicleSystem = 10
	NAMEVSTransport          NAMEVehicleSystem = 11
	NAMEVSFarmYardOperations NAMEVehicleSystem = 12
	NAMEVSPoweredAuxDevices  NAMEVehicleSystem = 13
	NAMEVSMowers             NAMEVehicleSystem = 14
	NAMEVSRakes              NAMEVehicleSystem = 15
	NAMEVSBalers             NAMEVehicleSystem = 16
	NAMEVSLoaders            NAMEVehicleSystem = 17
	NAMEVSCarts              NAMEVehicleSystem = 18
)

// NAMEFunctionPrimaryECU: Function 128 within Industry Group 2 Vehicle System
// 1 is "Tractor ECU" per ISO 11783-1 / SAE J1939-71; higher Vehicle Systems
// reuse Function 128 as a conventional "primary controller" slot.
const NAMEFunctionPrimaryECU NAMEFunction = 128

// Label returns a short human label for the Industry Group, or "" if the
// code is unrecognised.
func (ig NAMEIndustryGroup) Label() string {
	switch ig {
	case NAMEIndustryGlobal:
		return "Global"
	case NAMEIndustryOnHighway:
		return "On-Highway"
	case NAMEIndustryAgriculturalAndForestry:
		return "Agricultural & Forestry"
	case NAMEIndustryConstruction:
		return "Construction"
	case NAMEIndustryMarine:
		return "Marine"
	case NAMEIndustryIndustrialProcess:
		return "Industrial Process"
	}
	return ""
}

// AgLabel returns a short human label for a Vehicle System code interpreted
// within Industry Group 2 (Agricultural & Forestry), or "" if unrecognised.
// Vehicle System labels are Industry Group-dependent; this method covers the
// IG-2 namespace only.
//
//nolint:gocyclo // a flat lookup switch over the IG-2 Vehicle System codes; splitting it would hide the table.
func (vs NAMEVehicleSystem) AgLabel() string {
	switch vs {
	case NAMEVSAgNonSpecific:
		return "Non-specific"
	case NAMEVSTractor:
		return "Tractor"
	case NAMEVSTillage:
		return "Tillage"
	case NAMEVSSecondaryTillage:
		return "Secondary Tillage"
	case NAMEVSPlantersSeeders:
		return "Planters/Seeders"
	case NAMEVSFertilizers:
		return "Fertilizers"
	case NAMEVSSprayers:
		return "Sprayers"
	case NAMEVSHarvesters:
		return "Harvesters"
	case NAMEVSRootHarvesters:
		return "Root Harvesters"
	case NAMEVSForage:
		return "Forage"
	case NAMEVSIrrigation:
		return "Irrigation"
	case NAMEVSTransport:
		return "Transport"
	case NAMEVSFarmYardOperations:
		return "Farm Yard Operations"
	case NAMEVSPoweredAuxDevices:
		return "Powered Auxiliary Devices"
	case NAMEVSMowers:
		return "Mowers"
	case NAMEVSRakes:
		return "Rakes"
	case NAMEVSBalers:
		return "Balers"
	case NAMEVSLoaders:
		return "Loaders"
	case NAMEVSCarts:
		return "Carts"
	}
	return ""
}

// Label returns a short human label for the Function code where one is
// universally meaningful (Function 128 = Primary ECU across all Industry
// Group / Vehicle System combinations). Returns "" for codes whose meaning
// is Industry Group + Vehicle System-dependent.
func (f NAMEFunction) Label() string {
	if f == NAMEFunctionPrimaryECU {
		return "Primary ECU"
	}
	return ""
}

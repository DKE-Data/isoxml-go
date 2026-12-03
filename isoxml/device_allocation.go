package isoxml

import "encoding/hex"

// DeviceAllocation records which device(s) a task was planned for or actually
// processed with: a required 8-byte ClientNAME value, an optional ClientNAME
// bit-mask allowing a range of NAME values, an optional reference to a specific
// Device, and an optional AllocationStamp pinning the allocation in time.
type DeviceAllocation struct {
	ClientNAMEValue string           `xml:"A,attr"`
	ClientNAMEMask  string           `xml:"B,attr,omitempty"`
	DeviceIdRef     string           `xml:"C,attr,omitempty"`
	AllocationStamp *AllocationStamp `xml:"ASP,omitempty"`

	// node keeps what the fields cannot hold; see elementNode.
	node elementNode
}

// ClientNAMEValueParsed decodes the ClientNAMEValue hex string into a NAME.
func (d *DeviceAllocation) ClientNAMEValueParsed() (NAME, error) {
	return ParseNAME(d.ClientNAMEValue)
}

// ClientNAMEMaskParsed decodes the ClientNAMEMask hex string into a NAMEMask.
// An empty ClientNAMEMask returns the zero NAMEMask (all fields irrelevant);
// for matching semantics use Matches, which treats an empty mask as all-ones.
func (d *DeviceAllocation) ClientNAMEMaskParsed() (NAMEMask, error) {
	if d.ClientNAMEMask == "" {
		return NAMEMask{}, nil
	}
	return ParseNAMEMask(d.ClientNAMEMask)
}

// Matches reports whether the given NAME satisfies this allocation per the
// ISO 11783-10 spec's bit-level rule: (target & Mask) == (Value & Mask).
// When ClientNAMEMask is empty the mask defaults to all-ones, so only exact
// matches succeed; this mirrors how recorded (effective) allocations resolve
// back to their planned counterparts.
func (d *DeviceAllocation) Matches(target NAME) bool {
	valueBytes, err := hex.DecodeString(d.ClientNAMEValue)
	if err != nil || len(valueBytes) != 8 {
		return false
	}
	var maskBytes [8]byte
	if d.ClientNAMEMask == "" {
		for i := range maskBytes {
			maskBytes[i] = 0xFF
		}
	} else {
		mb, err := hex.DecodeString(d.ClientNAMEMask)
		if err != nil || len(mb) != 8 {
			return false
		}
		copy(maskBytes[:], mb)
	}
	targetHex := target.EncodeHex()
	targetBytes, err := hex.DecodeString(targetHex)
	if err != nil || len(targetBytes) != 8 {
		return false
	}
	for i := range 8 {
		if (targetBytes[i] & maskBytes[i]) != (valueBytes[i] & maskBytes[i]) {
			return false
		}
	}
	return true
}

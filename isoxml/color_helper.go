package isoxml

// VTColourARGB converts an ISO 11783-6 VT palette index to 0xAARRGGBB
// with alpha fixed to 0xFF (the VT palette defines no alpha).
func VTColourARGB(i uint8) uint32 {
	var r, g, b uint8
	switch {
	case i < 16:
		e := vtBase16[i]
		r, g, b = e[0], e[1], e[2]
	case i < 232:
		levels := [6]uint8{0x00, 0x33, 0x66, 0x99, 0xCC, 0xFF}
		n := int(i) - 16
		r = levels[n/36]
		g = levels[(n/6)%6]
		b = levels[n%6]
	default: // 232..255
		grey := uint8(8 + 10*(int(i)-232))
		r, g, b = grey, grey, grey
	}
	return 0xFF<<24 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

// ARGBToVTColour returns the VT palette index whose RGB is closest (squared
// Euclidean distance) to the low 24 bits of argb. The alpha byte is ignored.
func ARGBToVTColour(argb uint32) uint8 {
	r := uint8(argb >> 16)
	g := uint8(argb >> 8)
	b := uint8(argb)
	var bestIdx uint8
	bestDist := -1
	for i := range 256 {
		c := VTColourARGB(uint8(i))
		dr := int(r) - int(uint8(c>>16))
		dg := int(g) - int(uint8(c>>8))
		db := int(b) - int(uint8(c))
		d := dr*dr + dg*dg + db*db
		if bestDist < 0 || d < bestDist {
			bestDist = d
			bestIdx = uint8(i)
			if d == 0 {
				break
			}
		}
	}
	return bestIdx
}

var vtBase16 = [16][3]uint8{
	{0x00, 0x00, 0x00}, // 0  Black
	{0xFF, 0xFF, 0xFF}, // 1  White
	{0x00, 0x99, 0x00}, // 2  Green
	{0x00, 0x99, 0x99}, // 3  Teal
	{0x99, 0x00, 0x00}, // 4  Maroon
	{0x99, 0x00, 0x99}, // 5  Purple
	{0x99, 0x99, 0x00}, // 6  Olive
	{0xCC, 0xCC, 0xCC}, // 7  Silver
	{0x99, 0x99, 0x99}, // 8  Grey
	{0x00, 0x00, 0xFF}, // 9  Blue
	{0x00, 0xFF, 0x00}, // 10 Lime
	{0x00, 0xFF, 0xFF}, // 11 Cyan
	{0xFF, 0x00, 0x00}, // 12 Red
	{0xFF, 0x00, 0xFF}, // 13 Magenta
	{0xFF, 0xFF, 0x00}, // 14 Yellow
	{0x00, 0x00, 0x99}, // 15 Navy
}

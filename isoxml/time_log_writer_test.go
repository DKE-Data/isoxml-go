package isoxml_test

import (
	"encoding/binary"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

var updateTimeLogFixture = flag.Bool("update-timelog-fixture", false,
	"rewrite the binary files of testdata/taskdata/synthetic-timelog")

// tlgBytes builds binary time log records, little-endian as ISO 11783-10
// stores them.
type tlgBytes []byte

func (b tlgBytes) time(days uint16, ms int32) tlgBytes {
	return b.i32(ms).u16(days)
}

func (b tlgBytes) i32(v int32) tlgBytes {
	return binary.LittleEndian.AppendUint32(b, uint32(v))
}

func (b tlgBytes) u32(v uint32) tlgBytes {
	return binary.LittleEndian.AppendUint32(b, v)
}

func (b tlgBytes) i16(v int16) tlgBytes {
	return binary.LittleEndian.AppendUint16(b, uint16(v))
}

func (b tlgBytes) u16(v uint16) tlgBytes {
	return binary.LittleEndian.AppendUint16(b, v)
}

func (b tlgBytes) u8(v uint8) tlgBytes {
	return append(b, v)
}

// values appends a value count and the (index, value) pairs.
func (b tlgBytes) values(pairs ...[2]int32) tlgBytes {
	b = b.u8(uint8(len(pairs)))
	for _, p := range pairs {
		b = b.u8(uint8(p[0])).i32(p[1])
	}
	return b
}

// fullPosition appends the nine position fields of a PTN whose attributes
// are all logged.
func (b tlgBytes) fullPosition(north, east int32) tlgBytes {
	return b.i32(north).i32(east).i32(-1234).u8(4).i16(12).i16(-5).u8(200).u32(0xFFFFFFFF).u16(16950)
}

// syntheticTimeLog1 exercises every position field, repeated and earlier
// times, and damage: stray bytes, which the decoder reads as a record with
// a value index the header lacks, and after which IO-Tool's Java decoder
// resynchronised. See testdata/README.md.
func syntheticTimeLog1() []byte {
	const day, ms = 16950, 28_800_000
	var b tlgBytes
	b = b.time(day, ms).fullPosition(525000000, 134000000).
		values([2]int32{0, 3000}, [2]int32{1, 15000}, [2]int32{2, 42}, [2]int32{3, 1},
			[2]int32{4, -7}, [2]int32{5, 65535}, [2]int32{6, 100}, [2]int32{7, 9})
	// same time as before
	b = b.time(day, ms).fullPosition(525000001, 134000001).values([2]int32{3, 0})
	// southern hemisphere, one index logged twice
	b = b.time(day, ms+1000).fullPosition(-339000000, 184000000).values([2]int32{1, 100}, [2]int32{1, 200})
	// earlier than before, no values
	b = b.time(day, ms+500).fullPosition(525000002, 134000002).values()
	// bytes that form no plausible time, then a record
	b = append(b, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF)
	b = b.time(day, ms+2000).fullPosition(525000003, 134000003).values([2]int32{0, 1})
	// a value index the header does not declare
	b = b.time(day, ms+3000).fullPosition(525000004, 134000004).values([2]int32{0, 5}, [2]int32{200, 77})
	// the next day
	b = b.time(day+1, 1000).fullPosition(525000005, 134000005).values([2]int32{0, 6})
	// cut off after the latitude
	b = b.time(day+1, 2000).i32(525000006)
	return b
}

// syntheticTimeLog2 has a PTN that logs north, east and PDOP and fixes
// altitude, status and satellites in the header.
func syntheticTimeLog2() []byte {
	var b tlgBytes
	for i := range int32(3) {
		b = b.time(16951, 36_000_000+i*200).i32(525000000 + i).i32(134000000 - i).i16(int16(9 + i)).values([2]int32{0, 3000 + i})
	}
	return b
}

func TestWriteSyntheticTimeLogFixture(t *testing.T) {
	if !*updateTimeLogFixture {
		t.Skip("run with -update-timelog-fixture to rewrite the fixture")
	}
	dir := filepath.Join(fixtureRoot, "synthetic-timelog")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "TLG00001.BIN"), syntheticTimeLog1(), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "TLG00002.BIN"), syntheticTimeLog2(), 0o644))
}

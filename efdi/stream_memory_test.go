package efdi_test

import (
	"archive/zip"
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/DKE-Data/isoxml-go/efdi"
	"github.com/DKE-Data/isoxml-go/isoxml"
)

// Sizes of the memory test: at least 200 MiB of binary time log data in
// four time logs whose records log four values each.
const (
	memoryTimeLogBytes = 200 << 20
	memoryTimeLogs     = 4
	memoryValues       = 4
	// memoryPeakBound is the documented bound on the peak live heap of the
	// streaming conversions of this set; the README names it. They measure
	// about 3 MiB.
	memoryPeakBound = 16 << 20
)

// TestStream_BoundedMemory converts a generated ISOXML zip with at least
// 200 MiB of binary time logs to EFDI, exporting it with Skip and
// ReplaceTime, and the result back to ISOXML,
// through the streaming functions, and checks that the live heap stays
// under memoryPeakBound in both directions. The in-memory functions need
// about 25 times the time log size, here 5 GiB.
//
// It takes about a minute and is skipped with -short and with the race
// detector, which slows it down tenfold; CI runs it in a separate step.
func TestStream_BoundedMemory(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("converts 200 MiB; runs without -short and without -race")
	}
	dir := t.TempDir()
	header := largeHeader(t, memoryValues)
	recordSize := 6 + 8 + 1 + memoryValues*5 // time, north and east, count, values
	records := memoryTimeLogBytes/memoryTimeLogs/recordSize + 1
	isoxmlZip, isoxmlSize := writeLargeZip(t, filepath.Join(dir, "set.isoxml.zip"), records, header)
	require.GreaterOrEqual(t, uncompressedTimeLogBytes(t, isoxmlZip, isoxmlSize, ".BIN"), uint64(memoryTimeLogBytes))

	// The export moves the records, which copies none of them, and skips
	// some, which counts them first.
	efdiPath := filepath.Join(dir, "set.efdi.zip")
	replace := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	opts := efdi.ExportOptions{Skip: 1000, ReplaceTime: &replace}
	peak := peakLiveHeap(t, func() {
		set, err := isoxml.ReadTaskDataSetZip(isoxmlZip, isoxmlSize)
		require.NoError(t, err)
		stream, err := efdi.StreamTaskDataSet(t.Context(), set, time.UTC)
		require.NoError(t, err)
		out, err := os.Create(efdiPath)
		require.NoError(t, err)
		defer out.Close()
		require.NoError(t, stream.ExportZip(t.Context(), out, opts))
		require.NoError(t, out.Close())
	})
	t.Logf("ISOXML to EFDI: peak live heap %.1f MiB", float64(peak)/(1<<20))
	assert.Less(t, peak, uint64(memoryPeakBound), "peak live heap of the ISOXML to EFDI conversion")

	in, err := os.Open(efdiPath)
	require.NoError(t, err)
	defer in.Close()
	info, err := in.Stat()
	require.NoError(t, err)
	efdiBytes := uncompressedTimeLogBytes(t, in, info.Size(), ".bin")
	t.Logf("EFDI time logs: %.0f MiB, %.0f MiB as a zip", float64(efdiBytes)/(1<<20), float64(info.Size())/(1<<20))
	require.GreaterOrEqual(t, efdiBytes, uint64(memoryTimeLogBytes))
	peak = peakLiveHeap(t, func() {
		stream, err := efdi.StreamTimeLogSetZip(t.Context(), in, info.Size())
		require.NoError(t, err)
		require.NoError(t, stream.WriteISOXMLZip(t.Context(), io.Discard))
	})
	t.Logf("EFDI to ISOXML: peak live heap %.1f MiB", float64(peak)/(1<<20))
	assert.Less(t, peak, uint64(memoryPeakBound), "peak live heap of the EFDI to ISOXML conversion")
}

// peakLiveHeap runs fn and returns the largest live heap that a garbage
// collection found meanwhile. It lowers GOGC so that collections, and with
// them samples, come often.
func peakLiveHeap(t *testing.T, fn func()) uint64 {
	t.Helper()
	defer debug.SetGCPercent(debug.SetGCPercent(25))
	runtime.GC()
	var (
		mu      sync.Mutex
		peak    uint64
		stopped bool
	)
	sample := func() {
		s := []metrics.Sample{{Name: "/gc/heap/live:bytes"}}
		metrics.Read(s)
		mu.Lock()
		peak = max(peak, s[0].Value.Uint64())
		mu.Unlock()
	}
	// A cleanup runs after each collection that finds its object
	// unreachable; each one samples and arms the next.
	type sentinel struct {
		_ [64]byte
		_ *int
	}
	var arm func()
	arm = func() {
		runtime.AddCleanup(new(sentinel), func(struct{}) {
			sample()
			mu.Lock()
			defer mu.Unlock()
			if !stopped {
				go arm()
			}
		}, struct{}{})
	}
	arm()
	fn()
	runtime.GC()
	sample()
	mu.Lock()
	stopped = true
	defer mu.Unlock()
	return peak
}

// writeLargeZip writes a generated ISOXML set as a zip file, as IO-Tool
// stores uploads, and returns it opened with its size.
func writeLargeZip(t *testing.T, path string, records int, header *isoxml.TimeLogHeader) (f *os.File, size int64) {
	t.Helper()
	f, err := os.Create(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	w := isoxml.NewZipSetWriter(f)
	writeLargeSet(t, w, memoryTimeLogs, records, header)
	require.NoError(t, w.Close())
	size, err = f.Seek(0, io.SeekCurrent)
	require.NoError(t, err)
	return f, size
}

// uncompressedTimeLogBytes sums the sizes of the zip entries whose names
// end in ext, but the EFDI device description.
func uncompressedTimeLogBytes(t *testing.T, r io.ReaderAt, size int64, ext string) uint64 {
	t.Helper()
	zr, err := zip.NewReader(r, size)
	require.NoError(t, err)
	var n uint64
	for _, f := range zr.File {
		if filepath.Ext(f.Name) == ext && f.Name != efdi.DeviceDescriptionName {
			n += f.UncompressedSize64
		}
	}
	return n
}

// TestStream_BoundedMemoryRelaxed converts, in relaxed mode, a generated
// ISOXML zip with at least 200 MiB of binary time logs of which every
// tenth record is broken, exporting it with ReplaceTime so that the second
// half of the records lies beyond the time logs' 65535 days, and the
// result back to ISOXML. Both directions skip millions of records with a
// warning each, keep DefaultMaxWarnings of them, and stay under
// memoryPeakBound.
func TestStream_BoundedMemoryRelaxed(t *testing.T) {
	if testing.Short() || raceEnabled {
		t.Skip("converts 200 MiB; runs without -short and without -race")
	}
	dir := t.TempDir()
	recordSize := 6 + 8 + 1 + memoryValues*5
	records := memoryTimeLogBytes/memoryTimeLogs/recordSize + 1
	isoxmlZip, isoxmlSize := writeBrokenLargeZip(t, filepath.Join(dir, "broken.isoxml.zip"), records)
	require.GreaterOrEqual(t, uncompressedTimeLogBytes(t, isoxmlZip, isoxmlSize, ".BIN"), uint64(memoryTimeLogBytes))

	// The records span about 4 × records seconds; half of them are moved
	// beyond the last day a time log can hold.
	lastDay := time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, math.MaxUint16+1)
	replace := lastDay.Add(-time.Duration(memoryTimeLogs*records/2) * time.Second)
	efdiPath := filepath.Join(dir, "broken.efdi.zip")
	var toEFDI efdi.Warnings
	peak := peakLiveHeap(t, func() {
		set, err := isoxml.ReadTaskDataSetZip(isoxmlZip, isoxmlSize)
		require.NoError(t, err)
		stream, err := efdi.StreamTaskDataSet(t.Context(), set, time.UTC, efdi.Relaxed(&toEFDI))
		require.NoError(t, err)
		out, err := os.Create(efdiPath)
		require.NoError(t, err)
		defer out.Close()
		require.NoError(t, stream.ExportZip(t.Context(), out, efdi.ExportOptions{ReplaceTime: &replace}))
		require.NoError(t, out.Close())
	})
	t.Logf("ISOXML to EFDI, relaxed: peak live heap %.1f MiB, %d warnings", float64(peak)/(1<<20), toEFDI.Len())
	assert.Less(t, peak, uint64(memoryPeakBound), "peak live heap of the relaxed ISOXML to EFDI conversion")
	assert.Equal(t, memoryTimeLogs*((records+9)/10), toEFDI.Len(), "every tenth record")
	assert.Len(t, toEFDI.List(), efdi.DefaultMaxWarnings)

	in, err := os.Open(efdiPath)
	require.NoError(t, err)
	defer in.Close()
	info, err := in.Stat()
	require.NoError(t, err)
	var toISOXML efdi.Warnings
	peak = peakLiveHeap(t, func() {
		stream, err := efdi.StreamTimeLogSetZip(t.Context(), in, info.Size(), efdi.Relaxed(&toISOXML))
		require.NoError(t, err)
		require.NoError(t, stream.WriteISOXMLZip(t.Context(), io.Discard))
	})
	t.Logf("EFDI to ISOXML, relaxed: peak live heap %.1f MiB, %d warnings", float64(peak)/(1<<20), toISOXML.Len())
	assert.Less(t, peak, uint64(memoryPeakBound), "peak live heap of the relaxed EFDI to ISOXML conversion")
	assert.Greater(t, toISOXML.Len(), records, "the records beyond the last day")
	assert.Len(t, toISOXML.List(), efdi.DefaultMaxWarnings)
}

// writeBrokenLargeZip writes a set like writeLargeZip's whose every tenth
// record has a value index that the header lacks. It writes the binary
// files byte by byte, as the encoder refuses such records.
func writeBrokenLargeZip(t *testing.T, path string, records int) (f *os.File, size int64) {
	t.Helper()
	f, err := os.Create(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = f.Close() })
	zw := zip.NewWriter(f)
	header := largeHeader(t, memoryValues)
	var hx strings.Builder
	hx.WriteString(`<TIM A="" D="4"><PTN A="" B=""/>`)
	for i := range header.DataLogValues {
		fmt.Fprintf(&hx, `<DLV A="%04X" B="" C="DET1"/>`, header.DDIs[i])
	}
	hx.WriteString(`</TIM>`)
	var tlgs strings.Builder
	start := time.Date(2026, 6, 1, 6, 0, 0, 0, time.UTC)
	days := uint16(start.Sub(time.Date(1980, time.January, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	for l := range memoryTimeLogs {
		name := fmt.Sprintf("TLG%05d", l+1)
		fmt.Fprintf(&tlgs, `<TLG A="%s" C="1"/>`, name)
		w, err := zw.Create(name + ".XML")
		require.NoError(t, err)
		_, err = io.WriteString(w, hx.String())
		require.NoError(t, err)
		w, err = zw.Create(name + ".BIN")
		require.NoError(t, err)
		bw := bufio.NewWriter(w)
		rec := make([]byte, 0, 64)
		le := binary.LittleEndian
		for i := range records {
			ms := uint32(6*3600*1000 + i*1000)
			rec = le.AppendUint32(rec[:0], ms%(24*3600*1000))
			rec = le.AppendUint16(rec, days+uint16(ms/(24*3600*1000)))
			rec = le.AppendUint32(rec, uint32(int32(52e7)))
			rec = le.AppendUint32(rec, uint32(int32(8e7)))
			rec = append(rec, byte(memoryValues))
			for v := range memoryValues {
				index := byte(v)
				if i%10 == 0 && v == 0 {
					index = memoryValues + 5
				}
				rec = append(rec, index)
				rec = le.AppendUint32(rec, uint32(i*(v+1)%100_000))
			}
			_, err := bw.Write(rec)
			require.NoError(t, err)
		}
		require.NoError(t, bw.Flush())
	}
	w, err := zw.Create("TASKDATA.XML")
	require.NoError(t, err)
	_, err = fmt.Fprintf(w, largeTaskData, tlgs.String())
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	size, err = f.Seek(0, io.SeekCurrent)
	require.NoError(t, err)
	return f, size
}

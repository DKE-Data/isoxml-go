package efdi_test

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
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
